package cmd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const upgradeCovers = "On Linux this covers what came from apt, including the system itself, and from Flatpak.\n" +
	"Snap apps update themselves. Newer versions of the system, such as Ubuntu 26.04, aren't\n" +
	"offered here."

func findUpgrades(ctx context.Context) ([]upgrade, error) {
	var found []upgrade
	waiting, err := aptWaiting(ctx)
	if err != nil && !errors.Is(err, errOnlyApt) {
		return nil, fmt.Errorf("couldn't ask apt what is outdated: %w", err)
	}
	flatpaks, flatpakErr := exec.LookPath("flatpak")
	if err != nil && flatpakErr != nil {
		return nil, err
	}
	if flatpakErr == nil {
		text, err := english(ctx, flatpaks, "remote-ls", "--updates", "--app", "--columns=application,name,version")
		if err != nil {
			return nil, fmt.Errorf("couldn't ask Flatpak what is outdated: %w", err)
		}
		found = parseFlatpaks(text)
	}
	return append(found, aptUpgrades(waiting)...), nil
}

// parseFlatpaks reads lines with tabs between the ID, name and version.
func parseFlatpaks(text string) []upgrade {
	var found []upgrade
	for _, line := range strings.Split(text, "\n") {
		if fields := strings.Split(line, "\t"); len(fields) == 3 && onFlathub(fields[0]) {
			found = append(found, upgrade{name: fields[1], ids: []string{fields[0]}, kind: "flatpak", from: "from Flathub", to: fields[2]})
		}
	}
	return found
}

// aptUpgrades lists the ones on the checklist by name, and the rest as one, because they
// are parts of the system that belong together.
func aptUpgrades(waiting []aptPackage) []upgrade {
	var found []upgrade
	system := upgrade{name: "System and its apps", kind: "system"}
	for _, p := range waiting {
		if name := catalogName(p.name); name != p.name {
			found = append(found, upgrade{name: name, ids: []string{p.name}, kind: "apt", from: p.from, to: p.to})
		} else {
			system.ids = append(system.ids, p.name)
		}
	}
	if len(system.ids) > 0 {
		system.from = count(len(system.ids), "package")
		found = append(found, system)
	}
	return found
}

func installUpgrade(ctx context.Context, u upgrade) error {
	switch u.kind {
	case "flatpak":
		if text, err := exec.CommandContext(ctx, "flatpak", "update", "--noninteractive", "--assumeyes", u.ids[0]).CombinedOutput(); err != nil {
			return errors.New(lastLines(string(text)+"\n"+err.Error(), 3))
		}
		return nil
	case "system":
		// This one never removes anything, unlike apt's bigger upgrade.
		if err := refreshApt(); err != nil {
			return err
		}
		return aptChange(ctx, "upgrade", "--with-new-pkgs")
	}
	return aptInstall(ctx, append([]string{"--only-upgrade"}, u.ids...)...)
}
