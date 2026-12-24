package ui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// Copy puts plain ASCII text on the clipboard.
func Copy(text string) error {
	program := map[string]string{"darwin": "pbcopy", "windows": "clip"}[runtime.GOOS]
	if program == "" {
		return fmt.Errorf("copying does not work on %s yet", runtime.GOOS)
	}
	c := exec.Command(program)
	c.Stdin = strings.NewReader(text)
	return c.Run()
}
