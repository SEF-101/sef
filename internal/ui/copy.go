package ui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Copy puts plain ASCII text on the clipboard.
func Copy(text string) error {
	program := map[string][]string{"darwin": {"pbcopy"}, "windows": {"clip"}}[runtime.GOOS]
	if runtime.GOOS == "linux" {
		var err error
		if program, err = linuxClipboard(); err != nil {
			return err
		}
	}
	c := exec.Command(program[0], program[1:]...)
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

// linuxClipboard finds a program for the kind of desktop that's running.
func linuxClipboard() ([]string, error) {
	var choices [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		choices = append(choices, []string{"wl-copy"})
	}
	if os.Getenv("DISPLAY") != "" {
		choices = append(choices, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	if len(choices) == 0 {
		return nil, errors.New("copying needs a desktop, and this is a plain terminal")
	}
	for _, c := range choices {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c, nil
		}
	}
	return nil, errors.New("copying needs a small program. Install it with: sudo apt install wl-clipboard xclip")
}
