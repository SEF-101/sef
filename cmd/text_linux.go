package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

const (
	textFromScreen = "it\nreads one that you copied, such as a screenshot."
	mostTextPixels = 0 // no limit
)

func takePicture(ctx context.Context, in io.Reader, out io.Writer, path string) error {
	if err := askForPicture(in, out, "Take a screenshot of the text and copy it."); err != nil {
		return err
	}
	for _, c := range [][]string{{"wl-paste", "--type", "image/png"}, {"xclip", "-selection", "clipboard", "-target", "image/png", "-out"}} {
		if picture, err := exec.CommandContext(ctx, c[0], c[1:]...).Output(); err == nil && len(picture) > 0 {
			return os.WriteFile(path, picture, 0o600)
		}
	}
	return errors.New("there's no picture on the clipboard. This also needs a small program: sudo apt install wl-clipboard xclip")
}

func recognizeText(ctx context.Context, path string) (string, error) {
	reader, err := exec.LookPath("tesseract")
	if err != nil {
		return "", errors.New("this needs a free program called tesseract. Install it with: sef setup ocr")
	}
	text, err := output(ctx, reader, path, "stdout")
	if err != nil {
		return "", fmt.Errorf("tesseract couldn't read it: %w", err)
	}
	return text, nil
}
