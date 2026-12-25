package cmd

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/draw"
)

// mostPixels keeps a damaged or hostile file from using up all the memory.
const mostPixels = 200_000_000

func shrinkImage(ctx context.Context, path, dir string, level shrinkLevel) (string, error) {
	data, err := readPicture(ctx, path, dir)
	if err != nil {
		return "", err
	}
	small, ext, err := shrinkPicture(data, level)
	if err != nil {
		return "", err
	}
	made := filepath.Join(dir, "small"+ext)
	return made, os.WriteFile(made, small, 0o600)
}

// readPicture reads a picture, first turning kinds that Go can't open, such as HEIC,
// into one it can.
func readPicture(ctx context.Context, path, dir string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		return data, nil
	}
	path, err = filepath.Abs(path) // so a name starting with - isn't taken for an option
	if err != nil {
		return nil, err
	}
	var c *exec.Cmd
	converted := filepath.Join(dir, "converted.jpg")
	if runtime.GOOS == "darwin" {
		c = exec.CommandContext(ctx, "sips", "-s", "format", "jpeg", "-s", "formatOptions", "100", path, "--out", converted)
	} else if ext := strings.ToLower(filepath.Ext(path)); runtime.GOOS == "linux" && (ext == ".heic" || ext == ".heif") {
		// Photos from phones are made of tiles, and the ffmpeg in Ubuntu only opens one of them.
		heif := ""
		for _, name := range []string{"heif-dec", "heif-convert"} { // it was renamed
			if heif, err = exec.LookPath(name); err == nil {
				break
			}
		}
		if err != nil {
			return nil, errors.New("this needs a small free program for HEIC photos. Install it with: sef setup heic")
		}
		converted = filepath.Join(dir, "converted.png")
		c = exec.CommandContext(ctx, heif, path, converted)
	} else {
		ffmpeg, err := findFFmpeg()
		if err != nil {
			return nil, errNoFFmpeg
		}
		converted = filepath.Join(dir, "converted.png")
		c = exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-y", "-i", path, "-frames:v", "1", "-pix_fmt", "rgb24", converted)
	}
	if c.Run() != nil {
		return nil, errors.New("this isn't a picture sef can read")
	}
	return os.ReadFile(converted)
}

// openPicture decodes a picture and what a copy of it needs to look the same.
func openPicture(data []byte) (picture image.Image, about pictureInfo, format string, err error) {
	size, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, about, "", errors.New("this isn't a picture sef can read")
	}
	if size.Width*size.Height > mostPixels {
		return nil, about, "", errors.New("this picture is too big")
	}
	picture, _, err = image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, about, "", fmt.Errorf("couldn't read this picture: %w", err)
	}
	switch format {
	case "jpeg":
		about = jpegInfo(data)
	case "png":
		about = pngInfo(data)
	}
	if size.ColorModel == color.CMYKModel {
		about.profile = nil // it describes print colors, and the copy is RGB
	}
	return picture, about, format, nil
}

func shrinkPicture(data []byte, level shrinkLevel) (small []byte, ext string, err error) {
	picture, about, format, err := openPicture(data)
	if err != nil {
		return nil, "", err
	}
	picture = upright(scaleDown(picture, level.pixels), about.turn)

	var asJPEG, asPNG bytes.Buffer
	if format == "png" {
		encoder := png.Encoder{CompressionLevel: png.BestCompression}
		if err := encoder.Encode(&asPNG, picture); err != nil {
			return nil, "", err
		}
	}
	if format == "jpeg" || isOpaque(picture) {
		if err := jpeg.Encode(&asJPEG, picture, &jpeg.Options{Quality: level.quality}); err != nil {
			return nil, "", err
		}
	}
	// Screenshots are often smaller as PNG, and photos as JPG.
	if asJPEG.Len() == 0 || asPNG.Len() > 0 && asPNG.Len() <= asJPEG.Len() {
		return addPNGProfile(asPNG.Bytes(), about.profile), ".png", nil
	}
	return addJPEGProfile(asJPEG.Bytes(), about.profile), ".jpg", nil
}

func isOpaque(picture image.Image) bool {
	o, ok := picture.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

// scaleDown makes the longest side at most this many pixels, and never enlarges.
func scaleDown(picture image.Image, longest int) image.Image {
	w, h := picture.Bounds().Dx(), picture.Bounds().Dy()
	if max(w, h) <= longest {
		return picture
	}
	scale := float64(longest) / float64(max(w, h))
	box := image.Rect(0, 0, max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5)))
	var small draw.Image = image.NewRGBA(box)
	if _, gray := picture.(*image.Gray); gray {
		small = image.NewGray(box)
	}
	draw.CatmullRom.Scale(small, box, picture, picture.Bounds(), draw.Src, nil)
	return small
}

// upright turns a picture the way its camera said to. Phones save photos sideways
// with a note about it, and the copy doesn't keep notes.
func upright(picture image.Image, turn int) image.Image {
	if turn < 2 || turn > 8 {
		return picture
	}
	b := picture.Bounds()
	w, h := b.Dx(), b.Dy()
	box := image.Rect(0, 0, w, h)
	if turn >= 5 {
		box = image.Rect(0, 0, h, w)
	}
	turned := image.NewRGBA(box)
	for y := range h {
		for x := range w {
			var tx, ty int
			switch turn {
			case 2:
				tx, ty = w-1-x, y
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				tx, ty = x, h-1-y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			turned.Set(tx, ty, picture.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return turned
}

// pictureInfo is what a copy needs from the notes in a picture. The rest, such as
// where it was taken, is left behind.
type pictureInfo struct {
	turn    int    // 1 to 8, as cameras number it, or 0
	profile []byte // how to show its colors
}

const iccHeader = "ICC_PROFILE\x00"

func jpegInfo(data []byte) pictureInfo {
	var info pictureInfo
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker, length := data[i+1], int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xDA || length < 2 || i+2+length > len(data) {
			break // the picture itself starts here
		}
		body := data[i+4 : i+2+length]
		if exif, ok := bytes.CutPrefix(body, []byte("Exif\x00\x00")); ok && marker == 0xE1 && info.turn == 0 {
			info.turn = exifTurn(exif)
		}
		if part, ok := bytes.CutPrefix(body, []byte(iccHeader)); ok && marker == 0xE2 && len(part) > 2 {
			info.profile = append(info.profile, part[2:]...)
		}
		i += 2 + length
	}
	return info
}

// exifTurn finds the orientation, which is entry 0x0112 of the first list.
func exifTurn(exif []byte) int {
	if len(exif) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.LittleEndian
	if exif[0] == 'M' {
		order = binary.BigEndian
	}
	start := int(order.Uint32(exif[4:]))
	if start < 8 || start+2 > len(exif) {
		return 0
	}
	for n := range int(order.Uint16(exif[start:])) {
		entry := start + 2 + n*12
		if entry+12 > len(exif) {
			return 0
		}
		if order.Uint16(exif[entry:]) == 0x0112 {
			return int(order.Uint16(exif[entry+8:]))
		}
	}
	return 0
}

func pngInfo(data []byte) pictureInfo {
	for i := 8; i+12 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[i:]))
		if length < 0 || i+12+length > len(data) {
			break
		}
		body := data[i+8 : i+8+length]
		switch string(data[i+4 : i+8]) {
		case "IDAT":
			return pictureInfo{}
		case "iCCP":
			// A name, a zero, the kind of compression, then the profile.
			_, rest, ok := bytes.Cut(body, []byte{0})
			if !ok || len(rest) < 1 {
				return pictureInfo{}
			}
			packed, err := zlib.NewReader(bytes.NewReader(rest[1:]))
			if err != nil {
				return pictureInfo{}
			}
			profile, err := io.ReadAll(io.LimitReader(packed, 10<<20))
			if err != nil {
				return pictureInfo{}
			}
			return pictureInfo{profile: profile}
		}
		i += 12 + length
	}
	return pictureInfo{}
}

func addJPEGProfile(data, profile []byte) []byte {
	const room = 65535 - 2 - len(iccHeader) - 2
	parts := (len(profile) + room - 1) / room
	if parts == 0 || parts > 255 {
		return data
	}
	out := bytes.Clone(data[:2])
	for n := range parts {
		part := profile[n*room : min((n+1)*room, len(profile))]
		out = append(out, 0xFF, 0xE2)
		out = binary.BigEndian.AppendUint16(out, uint16(2+len(iccHeader)+2+len(part)))
		out = append(out, iccHeader...)
		out = append(out, byte(n+1), byte(parts))
		out = append(out, part...)
	}
	return append(out, data[2:]...)
}

func addPNGProfile(data, profile []byte) []byte {
	if len(profile) == 0 {
		return data
	}
	var body bytes.Buffer
	body.WriteString("iCCPicc\x00\x00")
	packer := zlib.NewWriter(&body)
	packer.Write(profile) // writing to memory can't fail
	packer.Close()
	const header = 8 + 25 // the signature and the first chunk
	out := bytes.Clone(data[:header])
	out = binary.BigEndian.AppendUint32(out, uint32(body.Len()-4))
	out = append(out, body.Bytes()...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body.Bytes()))
	return append(out, data[header:]...)
}
