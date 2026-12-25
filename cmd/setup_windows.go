package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func packageName(app setupApp) string { return app.winget }

var errNoWinget = errors.New("this needs winget, which comes with Windows 10 and 11. Get it by updating App Installer in the Microsoft Store")

func installedApps(ctx context.Context, apps []setupApp) (map[string]bool, error) {
	if _, err := exec.LookPath("winget"); err != nil {
		return nil, errNoWinget
	}
	dir, err := os.MkdirTemp("", "sef-setup-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	// winget's own list cuts off long names, and its export doesn't.
	file := filepath.Join(dir, "apps.json")
	text, runErr := exec.CommandContext(ctx, "winget", "export", "--output", file, "--source", "winget",
		"--accept-source-agreements", "--disable-interactivity").CombinedOutput()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("couldn't ask winget what is installed: %w\n    %s", errors.Join(runErr, err), lastLines(string(text), 3))
	}
	var found struct {
		Sources []struct {
			Packages []struct{ PackageIdentifier string }
		}
	}
	if err := json.Unmarshal(data, &found); err != nil {
		return nil, err
	}
	installed := map[string]bool{}
	for _, source := range found.Sources {
		for _, p := range source.Packages {
			installed[strings.ToLower(p.PackageIdentifier)] = true
		}
	}
	has := map[string]bool{}
	for _, app := range apps {
		has[app.id] = installed[strings.ToLower(app.winget)]
	}
	return has, nil
}

func prepareInstaller(_ context.Context, _ io.Reader, out io.Writer, _ bool) error {
	fmt.Fprint(out, "Windows may ask you to allow some apps to install.\n\n")
	return nil
}

func installApp(ctx context.Context, app setupApp) error {
	text, err := exec.CommandContext(ctx, "winget", "install", "--id", app.winget, "--exact", "--source", "winget",
		"--silent", "--no-upgrade", "--disable-interactivity",
		"--accept-package-agreements", "--accept-source-agreements").CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch uint32(exit.ExitCode()) {
		case 0x8A150061, 0x8A15002B: // it was already installed
			return nil
		}
		return fmt.Errorf("%s", lastLines(string(text), 3))
	}
	return err
}
