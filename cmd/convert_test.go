package cmd

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestConvertTarget(t *testing.T) {
	for _, test := range []struct{ path, to, want string }{
		{"a.HEIC", "", "jpg"}, {"a.webp", "", "jpg"}, {"a.mov", "", "mp4"}, {"a.png", "jpg", "jpg"}, {"a.heic", "png", "png"},
		{"a.jpg", "", ""}, {"a.mov", "jpg", ""}, {"a.jpg", "mp4", ""}, {"a.txt", "", ""},
	} {
		got, err := convertTarget(test.path, test.to)
		if got != test.want || (err == nil) != (test.want != "") {
			t.Errorf("%s to %q: got %q, %v", test.path, test.to, got, err)
		}
	}
}

func TestConvertPicture(t *testing.T) {
	profile := bytes.Repeat([]byte("profile!"), 1000)
	photo := withTurn(addJPEGProfile(asJPEG(t, photo(300, 200), 95), profile), 6)
	for _, to := range []string{"jpg", "png"} {
		made, err := convertPicture(photo, to, 0)
		if err != nil {
			t.Fatal(err)
		}
		picture, about, _, err := openPicture(made)
		if err != nil {
			t.Fatal(err)
		}
		if picture.Bounds().Dx() != 200 || picture.Bounds().Dy() != 300 || about.turn > 1 || !bytes.Equal(about.profile, profile) {
			t.Errorf("%s: got %v, turn %d, %d bytes of colors", to, picture.Bounds(), about.turn, len(about.profile))
		}
		// The red left half ends up on top.
		if r, _, b, _ := picture.At(100, 20).RGBA(); r < b {
			t.Errorf("%s is turned the wrong way", to)
		}
		if bytes.Contains(made, []byte("SECRET PLACE")) {
			t.Errorf("%s still says where it was taken", to)
		}
	}

	// See-through parts turn white in a JPG, not black.
	clear := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	clear.Set(0, 0, color.NRGBA{A: 1})
	made, err := convertPicture(asPNG(t, clear), "jpg", 0)
	if err != nil {
		t.Fatal(err)
	}
	picture, _, _, _ := openPicture(made)
	if r, g, b, _ := picture.At(10, 10).RGBA(); min(r, g, b) < 0xF000 {
		t.Error("clear parts should be white")
	}
}

func TestConvertFiles(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "AppData", "LocalAppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	dir := t.TempDir()
	wide, tall := filepath.Join(dir, "b.png"), filepath.Join(dir, "a.png")
	writeFile(t, wide, string(asPNG(t, photo(400, 200))))
	writeFile(t, tall, string(asPNG(t, photo(200, 400))))
	taken := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(wide, taken, taken); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	for _, want := range []string{"b.jpg", "b-2.jpg"} { // the second must not replace the first
		if err := convertFile(t.Context(), &out, wide, "jpg"); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(dir, want))
		if err != nil || !info.ModTime().Equal(taken) {
			t.Errorf("%s: %v", want, err)
		}
	}

	if err := convertToPDF(t.Context(), &out, []string{wide, tall}); err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(filepath.Join(dir, "b.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := api.PageDims(t.Context(), bytes.NewReader(pdf), model.NewDefaultConfiguration())
	if err != nil || len(pages) != 2 || pages[0].Width != 792 || pages[0].Height != 396 || pages[1].Width != 396 || pages[1].Height != 792 {
		t.Errorf("pages = %v, %v", pages, err)
	}

	if err := convertToPDF(t.Context(), &out, []string{wide, filepath.Join(dir, "clip.mov")}); err == nil {
		t.Error("a missing file should stop the whole PDF")
	}
	if left, _ := os.ReadDir(home); len(left) > 0 {
		t.Errorf("left %s in the home folder", left[0].Name())
	}
}
