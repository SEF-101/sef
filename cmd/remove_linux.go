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
)

const removeCovers = "On Linux this lists apps from Flathub, the Snap Store and apt. It won't remove one that\n" +
	"other parts of the system need."

func findRemovable(ctx context.Context) ([]removable, error) {
	var apps []removable
	if _, err := exec.LookPath("flatpak"); err == nil {
		text, err := output(ctx, "flatpak", "list", "--app", "--columns=application,name,installation")
		if err != nil {
			return nil, fmt.Errorf("couldn't ask Flatpak what is installed: %w", err)
		}
		for _, line := range strings.Split(text, "\n") {
			if f := strings.Split(line, "\t"); len(f) == 3 {
				apps = append(apps, removable{name: f[1], kind: "flatpak --" + strings.TrimSpace(f[2]), id: f[0]})
			}
		}
	}
	if _, err := exec.LookPath("snap"); err == nil {
		text, _ := english(ctx, "snap", "list") // an error only means there are none
		for _, name := range parseSnaps(text) {
			apps = append(apps, removable{name: name, kind: "snap", id: strings.TrimSuffix(name, " (Snap)")})
		}
	}
	return append(apps, aptApps(ctx)...), nil
}

// aptApps are the ones with an icon in the menu, and the tools that sef setup installs.
func aptApps(ctx context.Context) []removable {
	names := map[string]string{} // what each file or package is called
	owners := []string{"-S"}
	files, _ := filepath.Glob("/usr/share/applications/*.desktop")
	for _, file := range files {
		if entry, err := readDesktopEntry(file); err == nil && entry.settings["NoDisplay"] != "true" && entry.settings["Type"] == "Application" {
			names[file] = entry.name()
			owners = append(owners, file)
		}
	}
	var apps []removable
	add := func(name, id string) {
		if !slices.ContainsFunc(apps, func(app removable) bool { return app.id == id }) {
			apps = append(apps, removable{name: name, kind: "apt", id: id})
		}
	}
	for _, app := range availableApps() {
		if !onFlathub(app.linux) {
			if text, err := output(ctx, "dpkg-query", "--show", "--showformat", "${db:Status-Status}", app.linux); err == nil && text == "installed" {
				add(app.name, app.linux)
			}
		}
	}
	if len(owners) > 1 {
		// It exits with an error when a file belongs to no package.
		text, _ := english(ctx, "dpkg-query", owners...)
		for _, line := range strings.Split(text, "\n") {
			if owner, file, ok := strings.Cut(line, ": "); ok && names[file] != "" && !strings.Contains(owner, ",") {
				owner, _, _ = strings.Cut(owner, ":")
				add(names[file], owner)
			}
		}
	}
	return apps
}

func removeApp(ctx context.Context, app removable) error {
	kind, where, _ := strings.Cut(app.kind, " ")
	switch kind {
	case "flatpak":
		text, err := exec.CommandContext(ctx, "flatpak", "uninstall", where, "--noninteractive", "--assumeyes", app.id).CombinedOutput()
		if err != nil {
			return errors.New(lastLines(string(text)+"\n"+err.Error(), 3))
		}
		return nil
	case "snap":
		return asAdmin(ctx, "snap", "remove", app.id)
	}
	plan, err := english(ctx, "apt-get", "--simulate", "remove", app.id)
	// apt fails, but still says what it planned, when Linux can't run without a part of it.
	if others := alsoRemoved(plan, app.id); len(others) > 0 {
		return fmt.Errorf("this would also remove %s, so sef left it alone: %s", count(len(others), "other package"),
			strings.Join(others[:min(5, len(others))], ", "))
	}
	if err != nil {
		return errors.New("apt won't remove it, most likely because the system needs it")
	}
	return aptChange(ctx, "remove", app.id)
}

// alsoRemoved reads what else apt plans to take away.
func alsoRemoved(plan, id string) []string {
	var others []string
	for _, line := range strings.Split(plan, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "Remv" && f[1] != id && f[1] != aptExtras[id] {
			others = append(others, f[1])
		}
	}
	return others
}

func appLeftovers(_ context.Context, app removable) []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var places []string
	switch kind, _, _ := strings.Cut(app.kind, " "); kind {
	case "flatpak":
		places = []string{filepath.Join(home, ".var/app", app.id)}
	case "apt":
		config, _ := os.UserConfigDir()
		cache, _ := os.UserCacheDir()
		for _, dir := range []string{config, cache, dataDir()} {
			if dir != "" {
				places = append(places, filepath.Join(dir, app.id))
			}
		}
	} // Snap removes its own, and keeps a copy for a month.
	return slices.DeleteFunc(places, func(path string) bool { _, err := os.Lstat(path); return err != nil })
}
