package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/spf13/cobra"

	// These teach image.Decode more formats.
	_ "image/gif"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

var (
	pictureTypes = []string{".heic", ".heif", ".jpg", ".jpeg", ".png", ".webp", ".gif", ".tif", ".tiff", ".bmp"}
	videoTypes   = []string{".mov", ".mp4", ".m4v", ".avi", ".mkv", ".webm"}
)

// convertQuality keeps a JPG looking the same as its original.
const convertQuality = 92

func init() {
	var to string

	convert := &cobra.Command{
		Use:   "convert <file>...",
		Short: "Turn pictures and videos into kinds that open anywhere",
		Long: "Save a converted copy of each file next to it. The original is never changed.\n\n" +
			"iPhone photos (HEIC) and other pictures become JPG, and videos become MP4. Use --to\n" +
			"for something else: jpg, png, pdf or mp4. With --to pdf, all the pictures go in one\n" +
			"PDF, a page each, in the order you name them.\n\n" +
			"Copies leave out where and when they were taken, but keep the file's date.",
		Example: "  sef convert *.heic\n  sef convert clip.mov\n  sef convert page1.jpg page2.jpg --to pdf",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			to = strings.TrimPrefix(strings.ToLower(to), ".")
			if to == "jpeg" {
				to = "jpg"
			}
			if !slices.Contains([]string{"", "jpg", "png", "pdf", "mp4"}, to) {
				return fmt.Errorf("sef can't convert to %s. Pick jpg, png, pdf or mp4", to)
			}
			files := expandFiles(args)
			out := cmd.OutOrStdout()
			if to == "pdf" {
				return convertToPDF(cmd.Context(), out, files)
			}
			var errs []error
			for _, path := range files {
				if err := convertFile(cmd.Context(), out, path, to); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", path, err))
				}
			}
			return errors.Join(errs...)
		},
	}
	convert.Flags().StringVarP(&to, "to", "t", "", "what to make: jpg, png, pdf or mp4")
	rootCmd.AddCommand(convert)
}

// convertTarget picks what to turn a file into, and says why when it can't.
func convertTarget(path, to string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	picture, video := slices.Contains(pictureTypes, ext), slices.Contains(videoTypes, ext)
	switch {
	case !picture && !video:
		return "", errors.New("sef can convert HEIC, JPG, PNG, WebP, GIF, TIFF and BMP pictures, and MOV, MP4, AVI, MKV and WebM videos")
	case video && (to == "" || to == "mp4"):
		return "mp4", nil
	case video:
		return "", fmt.Errorf("a video can only become an MP4, not a %s", strings.ToUpper(to))
	case to == "mp4":
		return "", errors.New("a picture can't become a video")
	case to == "" && (ext == ".jpg" || ext == ".jpeg" || ext == ".png"):
		return "", errors.New("this already opens anywhere. To change it, say what to make, such as --to pdf")
	case to == "":
		return "jpg", nil
	}
	return to, nil
}

func convertFile(ctx context.Context, out io.Writer, path, to string) error {
	info, err := statFile(path)
	if err != nil {
		return err
	}
	if to, err = convertTarget(path, to); err != nil {
		return err
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext == "."+to || ext == ".jpeg" && to == "jpg" {
		fmt.Fprintf(out, "%s is already a %s.\n", path, strings.ToUpper(to))
		return nil
	}
	fmt.Fprintf(out, "Converting %s\n", path)
	dir, err := os.MkdirTemp("", "sef-convert-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	made := filepath.Join(dir, "done."+to)
	if to == "mp4" {
		err = convertVideo(ctx, path, made)
	} else {
		var data []byte
		if data, err = readPicture(ctx, path, dir); err == nil {
			if data, err = convertPicture(data, to, 0); err == nil {
				err = os.WriteFile(made, data, 0o600)
			}
		}
	}
	if err != nil {
		return err
	}
	return finishConvert(out, made, path, info.ModTime())
}

// finishConvert saves a result under the original's name and date.
func finishConvert(out io.Writer, made, original string, date time.Time) error {
	saved, err := saveCopy(made, strings.TrimSuffix(original, filepath.Ext(original)))
	if err != nil {
		return err
	}
	info, err := os.Stat(saved)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "  Saved %s (%s)\n", saved, ui.Size(info.Size()))
	return os.Chtimes(saved, time.Time{}, date)
}

func statFile(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, errors.Unwrap(err) // the path is already in the message
	}
	if info.IsDir() {
		return nil, errors.New("this is a folder. Name the files inside it instead")
	}
	return info, nil
}

// convertPicture turns a picture into a JPG or PNG that looks the same. The longest
// side is limited to this many pixels, unless that's 0.
func convertPicture(data []byte, to string, longest int) ([]byte, error) {
	picture, about, _, err := openPicture(data)
	if err != nil {
		return nil, err
	}
	if longest > 0 {
		picture = scaleDown(picture, longest)
	}
	picture = upright(picture, about.turn)
	var b bytes.Buffer
	if to == "png" {
		if err := png.Encode(&b, picture); err != nil {
			return nil, err
		}
		return addPNGProfile(b.Bytes(), about.profile), nil
	}
	if !isOpaque(picture) {
		// JPG can't be see-through, and would show black there.
		page := image.NewRGBA(picture.Bounds())
		draw.Draw(page, page.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(page, page.Bounds(), picture, picture.Bounds().Min, draw.Over)
		picture = page
	}
	if err := jpeg.Encode(&b, picture, &jpeg.Options{Quality: convertQuality}); err != nil {
		return nil, err
	}
	return addJPEGProfile(b.Bytes(), about.profile), nil
}

const (
	// pagePixels is sharp enough to print a full page at 300 dots per inch.
	pagePixels = 3300
	// pageLength is the long side of a page: 11 inches, in points.
	pageLength = 792
)

// convertToPDF puts pictures in one PDF. Every page has the shape of its picture.
func convertToPDF(ctx context.Context, out io.Writer, files []string) error {
	// Look at them all first: half a document is no use to anyone.
	var newest time.Time
	for _, path := range files {
		info, err := statFile(path)
		if err == nil && !slices.Contains(pictureTypes, strings.ToLower(filepath.Ext(path))) {
			err = errors.New("only pictures can become a PDF")
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	dir, err := os.MkdirTemp("", "sef-convert-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var pdf []byte
	for _, path := range files {
		fmt.Fprintf(out, "Adding %s\n", path)
		data, err := readPicture(ctx, path, dir)
		if err == nil {
			data, err = convertPicture(data, "jpg", pagePixels)
		}
		if err == nil {
			pdf, err = addPage(ctx, pdf, data)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	made := filepath.Join(dir, "done.pdf")
	if err := os.WriteFile(made, pdf, 0o600); err != nil {
		return err
	}
	return finishConvert(out, made, files[0], newest)
}

// addPage adds a JPG as the last page of a PDF, or starts a new one from nothing.
func addPage(ctx context.Context, pdf, picture []byte) ([]byte, error) {
	size, err := jpeg.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		return nil, err
	}
	scale := pageLength / float64(max(size.Width, size.Height))
	page := pdfcpu.DefaultImportConfig()
	page.PageDim = &types.Dim{Width: math.Max(1, float64(size.Width)*scale), Height: math.Max(1, float64(size.Height)*scale)}
	page.PageSize, page.UserDim = "", true
	page.Pos, page.Scale = types.Center, 1
	var before io.ReadSeeker
	if pdf != nil {
		before = bytes.NewReader(pdf)
	}
	var after bytes.Buffer
	err = api.ImportImages(ctx, before, &after, []io.Reader{bytes.NewReader(picture)}, page, model.NewDefaultConfiguration())
	return after.Bytes(), err
}

// convertVideo makes an H.264 MP4, which everything can play, at its full size.
func convertVideo(ctx context.Context, path, made string) error {
	path, err := filepath.Abs(path) // so a name starting with - isn't taken for an option
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		if exec.CommandContext(ctx, "avconvert", "--source", path, "--preset", "PresetHighestQuality", "--output", made, "--replace").Run() == nil {
			return nil
		}
		// It can't read every kind of video. ffmpeg can.
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return errNoFFmpeg
	}
	// H.264 needs even sizes.
	c := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-y", "-i", path,
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-c:v", "libx264", "-crf", "20", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k", "-map_metadata", "-1", "-movflags", "+faststart", made)
	if text, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't convert this video: %s", lastLines(string(text)+"\n"+err.Error(), 2))
	}
	return nil
}
