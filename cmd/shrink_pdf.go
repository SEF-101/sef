package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// pdfcpu would otherwise leave a settings folder on the computer.
func init() { api.DisableConfigDir() }

// shrinkPDF makes the pictures in a PDF smaller. Text, links and forms stay as they are.
func shrinkPDF(ctx context.Context, path, dir string, level shrinkLevel) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	settings := model.NewDefaultConfiguration()
	settings.ValidationMode = model.ValidationRelaxed
	doc, err := api.ReadAndValidate(ctx, bytes.NewReader(data), settings)
	if err != nil {
		return "", fmt.Errorf("couldn't read this PDF, which may be damaged or need a password: %w", err)
	}
	if doc.Encrypt != nil {
		return "", errors.New("this PDF is protected, so sef can't change it")
	}
	if doc.SignatureExist || bytes.Contains(data, []byte("/ByteRange")) {
		return "", errors.New("this PDF is signed, and a smaller copy would lose the signature")
	}
	for _, entry := range doc.Table {
		if entry == nil || entry.Free {
			continue
		}
		if stream, ok := entry.Object.(types.StreamDict); ok && stream.Image() {
			if small, ok := shrinkPDFImage(doc, stream, level); ok {
				entry.Object = small
			}
		}
	}
	made := filepath.Join(dir, "small.pdf")
	return made, api.WriteContextFile(ctx, doc, made)
}

// shrinkPDFImage returns a smaller version of a picture, or false to leave it alone.
func shrinkPDFImage(doc *model.Context, stream types.StreamDict, level shrinkLevel) (types.StreamDict, bool) {
	// These say which exact colors mean something, and shrinking changes colors a bit.
	for _, key := range []string{"Mask", "Decode"} {
		if _, found := stream.Find(key); found {
			return stream, false
		}
	}
	if mask := stream.BooleanEntry("ImageMask"); mask != nil && *mask {
		return stream, false
	}
	w, h := stream.IntEntry("Width"), stream.IntEntry("Height")
	if w == nil || h == nil || *w <= 0 || *h <= 0 || *w > mostPixels / *h {
		return stream, false
	}

	var picture image.Image
	if stream.HasSoleFilterNamed("DCTDecode") { // a JPEG
		decoded, err := jpeg.Decode(bytes.NewReader(stream.Raw))
		if err != nil {
			return stream, false
		}
		if _, cmyk := decoded.(*image.CMYK); cmyk {
			return stream, false
		}
		picture = decoded
	} else if stream.HasSoleFilterNamed("FlateDecode") { // plain pixels
		bits := stream.IntEntry("BitsPerComponent")
		if bits == nil || *bits != 8 {
			return stream, false
		}
		if err := stream.Decode(); err != nil {
			return stream, false
		}
		if picture = fromPixels(stream.Content, *w, *h, colorCount(doc, stream)); picture == nil {
			return stream, false
		}
	} else {
		return stream, false
	}

	picture = scaleDown(picture, level.pixels)
	var small bytes.Buffer
	if err := jpeg.Encode(&small, picture, &jpeg.Options{Quality: level.quality}); err != nil || small.Len() >= len(stream.Raw)/10*9 {
		return stream, false
	}
	made := stream.Clone().(types.StreamDict)
	made.Dict["Width"] = types.Integer(picture.Bounds().Dx())
	made.Dict["Height"] = types.Integer(picture.Bounds().Dy())
	made.Dict["Filter"] = types.Name("DCTDecode")
	made.Dict["Length"] = types.Integer(small.Len())
	delete(made.Dict, "DecodeParms")
	length := int64(small.Len())
	made.StreamLength, made.StreamLengthObjNr = &length, nil
	made.FilterPipeline = []types.PDFFilter{{Name: "DCTDecode"}}
	made.Raw, made.Content = small.Bytes(), nil
	return made, true
}

// colorCount is 1 for gray, 3 for RGB, and 0 for anything sef leaves alone.
func colorCount(doc *model.Context, stream types.StreamDict) int {
	object, found := stream.Find("ColorSpace")
	if !found {
		return 0
	}
	object, err := doc.Dereference(object)
	if err != nil {
		return 0
	}
	switch space := object.(type) {
	case types.Name:
		return map[types.Name]int{"DeviceGray": 1, "DeviceRGB": 3}[space]
	case types.Array:
		if len(space) < 2 {
			return 0
		}
		switch space[0] {
		case types.Name("CalGray"):
			return 1
		case types.Name("CalRGB"):
			return 3
		case types.Name("ICCBased"):
			profile, _, err := doc.DereferenceStreamDict(space[1])
			if err != nil || profile == nil {
				return 0
			}
			if n := profile.IntEntry("N"); n != nil && (*n == 1 || *n == 3) {
				return *n
			}
		}
	}
	return 0
}

func fromPixels(pixels []byte, w, h, colors int) image.Image {
	if colors == 0 || len(pixels) < w*h*colors {
		return nil
	}
	box := image.Rect(0, 0, w, h)
	if colors == 1 {
		return &image.Gray{Pix: pixels, Stride: w, Rect: box}
	}
	picture := image.NewRGBA(box)
	for i := range w * h {
		copy(picture.Pix[i*4:], pixels[i*3:i*3+3])
		picture.Pix[i*4+3] = 255
	}
	return picture
}
