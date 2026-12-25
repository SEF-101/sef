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
	textFromScreen = "drag a box\naround part of the screen."
	mostTextPixels = 0 // no limit
)

func takePicture(ctx context.Context, _ io.Reader, out io.Writer, path string) error {
	fmt.Fprint(out, "Drag a box around the text. Press Esc to cancel.\n\n")
	exec.CommandContext(ctx, "screencapture", "-i", "-x", path).Run()
	if _, err := os.Stat(path); err != nil {
		return errors.New("no picture was taken. If the box never showed up, allow your terminal in System Settings > Privacy & Security > Screen Recording")
	}
	return nil
}

// recognizeText uses what macOS itself uses for text in photos.
func recognizeText(ctx context.Context, path string) (string, error) {
	text, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", `
		ObjC.import('Vision')
		function run(argv) {
			const request = $.VNRecognizeTextRequest.alloc.init
			request.recognitionLevel = 0
			request.usesLanguageCorrection = true
			request.automaticallyDetectsLanguage = true
			const picture = $.VNImageRequestHandler.alloc.initWithURLOptions($.NSURL.fileURLWithPath(argv[0]), $.NSDictionary.dictionary)
			const error = Ref()
			if (!picture.performRequestsError($.NSArray.arrayWithObject(request), error)) throw new Error(ObjC.unwrap(error[0].localizedDescription))
			const lines = []
			for (let i = 0; i < request.results.count; i++)
				lines.push(ObjC.unwrap(request.results.objectAtIndex(i).topCandidates(1).objectAtIndex(0).string))
			return lines.join('\n')
		}`, path).Output() // it can warn about other things on the side
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("macOS couldn't read it: %s", lastLines(string(exit.Stderr), 1))
	}
	if err != nil {
		return "", err
	}
	return string(text), nil
}
