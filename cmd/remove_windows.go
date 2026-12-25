package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const removeCovers = "On Windows this lists the same apps as Settings, including ones from the Microsoft\n" +
	"Store. Some open their own uninstaller for you to finish."

func findRemovable(ctx context.Context) ([]removable, error) {
	programs, err := listPrograms()
	if err != nil {
		return nil, err
	}
	var apps []removable
	for _, p := range programs {
		app := removable{name: p.title, kind: "program", id: p.key, from: p.publisher}
		if !slices.Contains(apps, app) {
			apps = append(apps, app)
		}
	}
	var store []struct{ Name, ID string }
	// The Store and what installs apps have to stay.
	err = powershell(ctx, `
$names = @{}
Get-StartApps | Where-Object { $_.AppID -like '*!*' } | ForEach-Object { $names[($_.AppID -split '!')[0]] = $_.Name }
$list = Get-AppxPackage | Where-Object { $names[$_.PackageFamilyName] -and -not $_.IsFramework -and -not $_.NonRemovable -and
  $_.Name -notin 'Microsoft.WindowsStore', 'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsTerminal' } |
  ForEach-Object { @{ Name = $names[$_.PackageFamilyName]; ID = $_.PackageFullName } }
ConvertTo-Json @($list)`, &store)
	if err != nil {
		return nil, fmt.Errorf("couldn't list the apps from the Microsoft Store: %w", err)
	}
	for _, s := range store {
		// A few are in both lists, and one is enough.
		if !slices.ContainsFunc(apps, func(app removable) bool { return app.name == s.Name }) {
			apps = append(apps, removable{name: s.Name, kind: "store", id: s.ID})
		}
	}
	return apps, nil
}

func removeApp(ctx context.Context, app removable) error {
	if app.kind == "store" {
		text, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; Remove-AppxPackage '"+strings.ReplaceAll(app.id, "'", "''")+"'").CombinedOutput()
		if err != nil {
			return errors.New(lastLines(string(text), 3))
		}
		return nil
	}
	if _, err := exec.LookPath("winget"); err != nil {
		return errNoWinget
	}
	text, err := exec.CommandContext(ctx, "winget", "uninstall", "--product-code", app.id, "--silent", "--disable-interactivity",
		"--accept-source-agreements").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s\n    You can also remove it in Settings > Apps", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	// Some uninstallers hand over to another program and say they're done right away.
	for range 60 {
		programs, err := listPrograms()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(programs, func(p windowsProgram) bool { return p.key == app.id && p.title == app.name }) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return errors.New("its uninstaller hasn't finished. Look for its window, or remove it in Settings > Apps")
}

func appLeftovers(_ context.Context, app removable) []string {
	if app.kind != "program" { // Windows cleans up after Store apps
		return nil
	}
	var found []string
	for _, dir := range []string{os.Getenv("AppData"), os.Getenv("LocalAppData")} {
		for _, name := range windowsFolders(app.name, app.from) {
			path := filepath.Join(dir, name)
			if info, err := os.Stat(path); dir != "" && err == nil && info.IsDir() {
				found = append(found, path)
			}
		}
	}
	return found
}
