package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
)

const homebrewInstaller = "https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh"

func packageName(app setupApp) string { return app.brew }

// findBrew also looks where Homebrew installs itself, because a terminal that was
// already open doesn't know about it yet.
func findBrew() (string, error) {
	if path, err := exec.LookPath("brew"); err == nil {
		return path, nil
	}
	for _, path := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.New("Homebrew isn't installed")
}

func installedApps(ctx context.Context, apps []setupApp) (map[string]bool, error) {
	byBrew := map[string]bool{}
	if brew, err := findBrew(); err == nil {
		for _, kind := range []string{"--cask", "--formula"} {
			text, err := output(ctx, brew, "list", kind, "-1")
			if err != nil {
				return nil, fmt.Errorf("couldn't ask Homebrew what is installed: %w", err)
			}
			for _, name := range strings.Fields(text) {
				byBrew[name] = true
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, app := range apps {
		found := byBrew[app.brew]
		if app.bundle != "" {
			for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
				if _, err := os.Stat(filepath.Join(dir, app.bundle+".app")); err == nil {
					found = true
				}
			}
		}
		if app.command != "" {
			if _, err := exec.LookPath(app.command); err == nil {
				found = true
			}
		}
		has[app.id] = found
	}
	return has, nil
}

// prepareInstaller offers to install Homebrew on a Mac that doesn't have it.
func prepareInstaller(ctx context.Context, in io.Reader, out io.Writer, yes bool) error {
	if _, err := findBrew(); err == nil {
		fmt.Fprint(out, "Some apps ask for your Mac password.\n\n")
		return nil
	}
	fmt.Fprint(out, "This needs Homebrew, the free app installer for Mac. Installing it takes a few\n"+
		"minutes and asks for your Mac password.\n\n")
	if !yes && !ui.Confirm(in, out, "Install Homebrew from brew.sh?") {
		return errors.New("nothing was installed, because it needs Homebrew")
	}
	dir, err := os.MkdirTemp("", "sef-homebrew-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "install.sh")
	// Download all of it first, so a dropped connection can't run half a script.
	if err := exec.CommandContext(ctx, "curl", "-fsSL", "-o", script, homebrewInstaller).Run(); err != nil {
		return fmt.Errorf("couldn't download Homebrew: %w", err)
	}
	c := exec.CommandContext(ctx, "/bin/bash", script)
	c.Env = append(os.Environ(), "NONINTERACTIVE=")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, out, out
	if err := c.Run(); err != nil {
		return fmt.Errorf("Homebrew didn't install: %w", err)
	}
	_, err = findBrew()
	return err
}

func installApp(ctx context.Context, app setupApp) error {
	brew, err := findBrew()
	if err != nil {
		return err
	}
	kind := "--cask"
	if app.command != "" {
		kind = "--formula"
	}
	c := exec.CommandContext(ctx, brew, "install", kind, app.brew)
	c.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1")
	c.Stdin = os.Stdin
	// Password questions go straight to the terminal, so they still show.
	text, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", lastLines(string(text), 3))
	}
	return nil
}
