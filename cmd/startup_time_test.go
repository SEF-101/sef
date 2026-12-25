package cmd

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// A terminal question at startup holds up every command for 5 seconds in
// terminals that don't answer it. See internal/quiet.
func TestStartingAsksTheTerminalNothing(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("uses the Mac's script command to pretend to be a terminal")
	}
	c := exec.Command("script", "-q", "/dev/null", buildSef(t, "1.2.3"), "--version")
	c.Env = append(c.Environ(), "TERM=xterm-256color")
	out, err := c.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "1.2.3") {
		t.Fatalf("%q, %v", out, err)
	}
	if strings.Contains(string(out), "\x1b]") {
		t.Errorf("asked the terminal something: %q", out)
	}
}
