package cmd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	startupSettings = "your desktop's startup settings"
	startupNote     = "Parts of the desktop itself aren't listed."
)

const everyonesStartup = "/etc/xdg/autostart"

func ownStartup() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "autostart"), err
}

// startupItems reads the folder for everyone and the person's own. A file in the second
// replaces the one with the same name in the first.
func startupItems(context.Context) ([]startupItem, error) {
	own, err := ownStartup()
	if err != nil {
		return nil, err
	}
	return listStartup(everyonesStartup, own, os.Getenv("XDG_CURRENT_DESKTOP"))
}

func listStartup(everyones, own, desktop string) ([]startupItem, error) {
	var items []startupItem
	seen := map[string]bool{}
	var errs []error
	for _, dir := range []string{own, everyones} {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) != ".desktop" || seen[entry.Name()] {
				continue
			}
			seen[entry.Name()] = true
			d, err := readDesktopEntry(filepath.Join(dir, entry.Name()))
			if err != nil {
				errs = append(errs, err)
				continue
			}
			original, _ := readDesktopEntry(filepath.Join(everyones, entry.Name()))
			// These are how a desktop marks its own parts, and what belongs to others.
			if d.settings["NoDisplay"] == "true" || original.settings["NoDisplay"] == "true" || !runsOn(d.settings, desktop) {
				continue
			}
			items = append(items, desktopItem(d, own))
		}
	}
	return items, errors.Join(errs...)
}

func runsOn(settings map[string]string, desktop string) bool {
	names := strings.Split(strings.ToLower(desktop), ":")
	listed := func(key string) bool {
		return slices.ContainsFunc(strings.Split(strings.ToLower(settings[key]), ";"), func(name string) bool {
			return name != "" && slices.Contains(names, name)
		})
	}
	return !listed("NotShowIn") && (settings["OnlyShowIn"] == "" || listed("OnlyShowIn"))
}

func desktopItem(d desktopEntry, own string) startupItem {
	item := startupItem{name: d.name(), id: strings.TrimSuffix(filepath.Base(d.file), ".desktop"), detail: d.settings["Exec"]}
	item.on = d.settings["Hidden"] != "true" && d.settings["X-GNOME-Autostart-enabled"] != "false"
	item.set = func(_ context.Context, on bool) error {
		text, err := os.ReadFile(d.file)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(own, 0o755); err != nil {
			return err
		}
		// Always the person's own copy: the other one is for everyone.
		return os.WriteFile(filepath.Join(own, filepath.Base(d.file)), []byte(switchEntry(string(text), on)), 0o644)
	}
	return item
}

// switchEntry turns a .desktop file on or off and leaves the rest as it was.
func switchEntry(text string, on bool) string {
	hidden := "Hidden=true"
	if on {
		hidden = "Hidden=false"
	}
	var lines []string
	section := ""
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			section = trimmed
		}
		if key, _, _ := strings.Cut(trimmed, "="); section == "[Desktop Entry]" && (key == "Hidden" || key == "X-GNOME-Autostart-enabled") {
			continue
		}
		lines = append(lines, line)
		if trimmed == "[Desktop Entry]" {
			lines = append(lines, hidden)
		}
	}
	return strings.Join(lines, "\n")
}

// startupApp finds an installed app that could be added.
func startupApp(name string) (startupItem, bool) {
	own, err := ownStartup()
	if err != nil {
		return startupItem{}, false
	}
	for _, dir := range appFolders() {
		files, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
		for _, file := range files {
			d, err := readDesktopEntry(file)
			if err != nil || d.settings["NoDisplay"] == "true" {
				continue
			}
			item := desktopItem(d, own)
			if strings.EqualFold(item.name, name) || strings.EqualFold(item.id, name) {
				item.on = false // it's an app, and not something at startup yet
				return item, true
			}
		}
	}
	return startupItem{}, false
}
