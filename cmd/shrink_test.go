package cmd

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// photo is a made-up picture with a red left half and some grain, like a real one.
func photo(w, h int) *image.RGBA {
	random := rand.New(rand.NewPCG(1, 2))
	p := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			grain := uint8(random.IntN(30))
			c := color.RGBA{20 + grain, uint8(y*200/h) + grain, 200 + grain, 255}
			if x < w/2 {
				c = color.RGBA{220 + grain, 20 + grain, 20 + grain, 255}
			}
			p.SetRGBA(x, y, c)
		}
	}
	return p
}

func asJPEG(t *testing.T, p image.Image, quality int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, p, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func asPNG(t *testing.T, p image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, p); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withTurn adds the note phones use for photos saved sideways, plus a made-up place.
func withTurn(data []byte, turn uint16) []byte {
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	exif = binary.BigEndian.AppendUint16(exif, turn)
	exif = append(exif, "\x00\x00\x00\x00\x00\x00SECRET PLACE"...)
	out := append(bytes.Clone(data[:2]), 0xFF, 0xE1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(exif)+2))
	return append(append(out, exif...), data[2:]...)
}

func TestShrinkPhoto(t *testing.T) {
	profile := bytes.Repeat([]byte("profile!"), 10_000) // needs two parts
	data := addJPEGProfile(asJPEG(t, photo(3000, 2000), 95), profile)
	small, ext, err := shrinkPicture(withTurn(data, 6), shrinkLevels[1])
	if err != nil {
		t.Fatal(err)
	}
	if ext != ".jpg" || len(small) >= len(data)/2 {
		t.Errorf("got %s with %d bytes from %d", ext, len(small), len(data))
	}
	if bytes.Contains(small, []byte("SECRET")) {
		t.Error("the copy still says where it was taken")
	}
	if !bytes.Equal(jpegInfo(small).profile, profile) {
		t.Error("the color profile got lost")
	}
	p, err := jpeg.Decode(bytes.NewReader(small))
	if err != nil {
		t.Fatal(err)
	}
	// Turned a quarter to the right: the red left half is now the top.
	if b := p.Bounds(); b.Dx() != 1280 || b.Dy() != 1920 {
		t.Fatalf("size is %v", b)
	}
	top, _, _, _ := p.At(640, 200).RGBA()
	bottom, _, _, _ := p.At(640, 1700).RGBA()
	if top>>8 < 180 || bottom>>8 > 90 {
		t.Errorf("turned the wrong way: red is %d on top and %d below", top>>8, bottom>>8)
	}
}

func TestShrinkPNG(t *testing.T) {
	encode := func(p image.Image) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, p); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if _, ext, err := shrinkPicture(encode(photo(800, 600)), shrinkLevels[0]); err != nil || ext != ".jpg" {
		t.Errorf("a photo should become a JPG, got %s, %v", ext, err)
	}
	// See-through pictures have to stay PNG, with their colors described the same way.
	clear := photo(800, 600)
	clear.SetRGBA(5, 5, color.RGBA{})
	small, ext, err := shrinkPicture(addPNGProfile(encode(clear), []byte("my colors")), shrinkLevels[0])
	if err != nil || ext != ".png" {
		t.Fatalf("got %s, %v", ext, err)
	}
	if _, err := png.Decode(bytes.NewReader(small)); err != nil {
		t.Error(err)
	}
	if got := string(pngInfo(small).profile); got != "my colors" {
		t.Errorf("color profile = %q", got)
	}
	if _, _, err := shrinkPicture([]byte("not a picture"), shrinkLevels[0]); err == nil {
		t.Error("nonsense should be refused")
	}
}

func TestUprightKeepsEveryPixel(t *testing.T) {
	p := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range 6 {
		p.SetRGBA(i%3, i/3, color.RGBA{uint8(i + 1), 0, 0, 255})
	}
	// Read left to right, top to bottom, for each way a camera can be held.
	for turn, want := range map[int]string{1: "123456", 2: "321654", 3: "654321", 4: "456123", 5: "142536", 6: "415263", 7: "635241", 8: "362514"} {
		q, got := upright(p, turn), ""
		for y := range q.Bounds().Dy() {
			for x := range q.Bounds().Dx() {
				r, _, _, _ := q.At(x, y).RGBA()
				got += string(rune('0' + r>>8))
			}
		}
		if got != want {
			t.Errorf("turn %d gave %s, want %s", turn, got, want)
		}
	}
}

func TestShrinkFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trip.jpg")
	data := asJPEG(t, photo(3000, 2000), 98)
	writeFile(t, path, string(data))
	run := func(limit int64) (string, error) {
		var out strings.Builder
		err := shrinkFile(t.Context(), &out, path, limit)
		return out.String(), err
	}
	for _, name := range []string{"trip-small.jpg", "trip-small-2.jpg"} {
		if _, err := run(0); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() >= int64(len(data)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := run(150_000); err != nil {
		t.Error(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "trip-small-3.jpg")); err != nil || info.Size() > 150_000 {
		t.Errorf("not under the limit: %v", err)
	}
	if out, err := run(100); err == nil {
		t.Errorf("an impossible limit should say so:\n%s", out)
	}
	if out, _ := run(1e9); !strings.Contains(out, "already under") {
		t.Errorf("got %s", out)
	}
	if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, data) {
		t.Error("the original changed")
	}
}

func TestShrinkPDF(t *testing.T) {
	dir := t.TempDir()
	picture := filepath.Join(dir, "scan.jpg")
	writeFile(t, picture, string(asJPEG(t, photo(3000, 2000), 98)))
	path := filepath.Join(dir, "scan.pdf")
	if err := api.ImportImagesFile(t.Context(), []string{picture}, path, nil, nil); err != nil {
		t.Fatal(err)
	}
	made, err := shrinkPDF(t.Context(), path, t.TempDir(), shrinkLevels[1])
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	after, err := os.Stat(made)
	if err != nil || after.Size() > before.Size()/2 {
		t.Errorf("%d bytes became %d, %v", before.Size(), after.Size(), err)
	}
	if err := api.ValidateFile(t.Context(), made, nil, nil); err != nil {
		t.Error(err)
	}
}

func TestParseSize(t *testing.T) {
	for text, want := range map[string]int64{"25MB": 25e6, "1.5 gb": 1.5e9, "800k": 8e5, "500": 500, "10m": 1e7} {
		if got, err := parseSize(text); err != nil || got != want {
			t.Errorf("%s = %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"", "big", "-5MB", "0", "nan"} {
		if got, err := parseSize(text); err == nil {
			t.Errorf("%q gave %d", text, got)
		}
	}
}
