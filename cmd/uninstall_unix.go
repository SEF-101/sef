//go:build !windows

package cmd

import (
	"os"
	"path/filepath"
	"strings"
)

// installedProgram is where install.sh puts sef.
func installedProgram() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "sef"), err
}

// Other tools share ~/.local/bin, so its PATH line stays. See leftoverNote.
func hasPathEntry(string) (bool, error) { return false, nil }
func removePathEntry(string) error      { return nil }

func removeProgram(path string) error { return os.Remove(path) }

func leftoverNote() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	zsh := os.Getenv("ZDOTDIR")
	if zsh == "" {
		zsh = home
	}
	for _, file := range []string{filepath.Join(zsh, ".zshrc"), filepath.Join(home, ".bash_profile"), filepath.Join(home, ".bashrc")} {
		text, err := os.ReadFile(file)
		if err == nil && strings.Contains(string(text), "# added by the sef installer") {
			return "The installer's PATH line is still in " + file + ". It's harmless, and other tools may use it."
		}
	}
	return ""
}
