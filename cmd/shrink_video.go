package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var errNoFFmpeg = errors.New("this needs a free program called ffmpeg. Install it with: sef setup ffmpeg")

// shrinkVideo uses the converter that comes with a Mac, or else ffmpeg.
func shrinkVideo(ctx context.Context, path, dir string, level shrinkLevel) (string, error) {
	made := filepath.Join(dir, "small.mp4")
	path, err := filepath.Abs(path) // so a name starting with - isn't taken for an option
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		preset := map[int]string{1080: "Preset1920x1080", 720: "Preset1280x720", 540: "Preset960x540", 480: "Preset640x480"}[level.height]
		if exec.CommandContext(ctx, "avconvert", "--source", path, "--preset", preset, "--output", made, "--replace").Run() == nil {
			return made, nil
		}
		// It can't read every kind of video. ffmpeg can.
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return "", errNoFFmpeg
	}
	// Limit the short side, so upright phone videos stay as sharp as wide ones.
	short := strconv.Itoa(level.height)
	scale := "scale='if(gt(iw,ih),-2,min(" + short + ",trunc(iw/2)*2))':'if(gt(iw,ih),min(" + short + ",trunc(ih/2)*2),-2)'"
	c := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-y", "-i", path,
		"-vf", scale, "-c:v", "libx264", "-crf", strconv.Itoa(level.crf), "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k", "-map_metadata", "-1", "-movflags", "+faststart", made)
	if text, err := c.CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(text)), "\n")
		return "", fmt.Errorf("couldn't convert this video: %s", lines[len(lines)-1])
	}
	return made, nil
}

func findFFmpeg() (string, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil && runtime.GOOS == "windows" {
		// Terminals that were open before it was installed don't know where it is yet.
		path = filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "WinGet", "Links", "ffmpeg.exe")
		_, err = os.Stat(path)
	}
	return path, err
}
