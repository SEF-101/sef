package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// shrinkLevel is how hard to squeeze a file. Later ones are smaller and rougher.
type shrinkLevel struct {
	pixels  int // the longest side of a picture
	quality int // of a picture, out of 100
	height  int // of a video, or its width if it was filmed upright
	crf     int // of a video made with ffmpeg: higher is rougher
}

var shrinkLevels = []shrinkLevel{
	{2560, 82, 1080, 24},
	{1920, 75, 720, 27},
	{1280, 65, 540, 30},
	{960, 50, 480, 33},
}

// shrinker writes a smaller copy of a file into dir and returns where it is.
type shrinker func(ctx context.Context, path, dir string, level shrinkLevel) (string, error)

func shrinkerFor(path string) (shrinker, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".heic":
		return shrinkImage, nil
	case ".pdf":
		return shrinkPDF, nil
	case ".mov", ".mp4", ".m4v", ".avi", ".mkv", ".webm":
		return shrinkVideo, nil
	}
	return nil, errors.New("sef can shrink JPG, PNG and HEIC pictures, MOV, MP4, AVI, MKV and WebM videos, and PDFs")
}

func init() {
	var under string

	shrink := &cobra.Command{
		Use:   "shrink <file>...",
		Short: "Make pictures, videos and PDFs small enough to send",
		Long: "Save a smaller copy of each file next to it, with -small added to its name. The\n" +
			"original is never changed.\n\n" +
			"With --under, sef keeps lowering the quality until the copy fits. Most email takes\n" +
			"up to 25 MB. Copies of pictures and videos leave out where they were taken.",
		Example: "  sef shrink trip.mov\n  sef shrink scan.pdf --under 10MB\n  sef shrink *.jpg",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var limit int64
			if under != "" {
				var err error
				if limit, err = parseSize(under); err != nil {
					return err
				}
			}
			out := cmd.OutOrStdout()
			var errs []error
			for _, path := range expandFiles(args) {
				if err := shrinkFile(cmd.Context(), out, path, limit); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", path, err))
				}
			}
			return errors.Join(errs...)
		},
	}
	shrink.Flags().StringVarP(&under, "under", "u", "", "keep shrinking until it fits, such as 25MB")
	rootCmd.AddCommand(shrink)
}

// expandFiles fills in patterns like *.jpg, which Windows leaves to the program.
func expandFiles(args []string) []string {
	var files []string
	for _, arg := range args {
		if _, err := os.Lstat(arg); err != nil {
			if found, err := filepath.Glob(arg); err == nil && len(found) > 0 {
				files = append(files, found...)
				continue
			}
		}
		files = append(files, arg)
	}
	return files
}

func shrinkFile(ctx context.Context, out io.Writer, path string, limit int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return errors.Unwrap(err) // the path is already in the message
	}
	if info.IsDir() {
		return errors.New("this is a folder. Name the files inside it instead")
	}
	shrink, err := shrinkerFor(path)
	if err != nil {
		return err
	}
	before := info.Size()
	if limit > 0 && before <= limit {
		fmt.Fprintf(out, "%s is already under %s (%s).\n", path, ui.Size(limit), ui.Size(before))
		return nil
	}
	fmt.Fprintf(out, "Shrinking %s\n", path)

	levels := shrinkLevels
	if limit == 0 {
		levels = levels[:1]
	}
	best, size := "", before
	for _, level := range levels {
		dir, err := os.MkdirTemp("", "sef-shrink-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		made, err := shrink(ctx, path, dir, level)
		if err != nil {
			return err
		}
		info, err := os.Stat(made)
		if err != nil {
			return err
		}
		if info.Size() < size {
			best, size = made, info.Size()
		}
		if limit > 0 && size <= limit {
			break
		}
	}
	// Saving a few percent isn't worth a second copy.
	if best == "" || limit == 0 && size > before/20*19 {
		fmt.Fprintf(out, "  %s can't get much smaller. No copy was made.\n", ui.Size(before))
		return nil
	}
	saved, err := saveSmall(best, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "  %s → %s  %s\n", ui.Size(before), ui.Size(size), saved)
	if limit > 0 && size > limit {
		return fmt.Errorf("this is as small as sef can make it, and it's still over %s", ui.Size(limit))
	}
	return nil
}

// saveSmall puts a finished copy next to the original without replacing anything.
func saveSmall(made, original string) (string, error) {
	from, err := os.Open(made)
	if err != nil {
		return "", err
	}
	defer from.Close()
	base := strings.TrimSuffix(original, filepath.Ext(original)) + "-small"
	for n := 1; ; n++ {
		path := base + filepath.Ext(made)
		if n > 1 {
			path = fmt.Sprintf("%s-%d%s", base, n, filepath.Ext(made))
		}
		to, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(to, from)
		if err = errors.Join(err, to.Close()); err != nil {
			os.Remove(path) // half a file is worse than none
		}
		return path, err
	}
}

// parseSize reads sizes like 25MB, 1.5 gb or 800k.
func parseSize(text string) (int64, error) {
	number := strings.TrimSuffix(strings.ToUpper(strings.ReplaceAll(text, " ", "")), "B")
	unit := 1.0
	for suffix, size := range map[string]float64{"K": 1e3, "M": 1e6, "G": 1e9} {
		if rest, ok := strings.CutSuffix(number, suffix); ok {
			number, unit = rest, size
			break
		}
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || !(value > 0 && value < 1e9) {
		return 0, fmt.Errorf("%q isn't a size. Try something like 25MB", text)
	}
	return int64(value * unit), nil
}
