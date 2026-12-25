package cmd

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// otherApps are the ones that sef setup can't install: Flatpaks, Snaps and programs that
// were put in /opt. What came with the system comes with the new one too.
func otherApps(known []setupApp) ([]string, error) {
	ctx := context.Background()
	var names []string
	if _, err := exec.LookPath("flatpak"); err == nil {
		text, err := output(ctx, "flatpak", "list", "--app", "--columns=application,name")
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(text, "\n") {
			id, name, ok := strings.Cut(line, "\t")
			if ok && !slices.ContainsFunc(known, func(app setupApp) bool { return app.linux == id }) {
				names = append(names, name)
			}
		}
	}
	if _, err := exec.LookPath("snap"); err == nil {
		text, _ := english(ctx, "snap", "list") // an error only means there are none
		names = append(names, parseSnaps(text)...)
	}
	entries, _ := os.ReadDir("/opt")
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "containerd" {
			names = append(names, entry.Name())
		}
	}
	var others []string
	for _, name := range names {
		if !isKnownApp(name, known) && !slices.ContainsFunc(known, func(app setupApp) bool { return strings.EqualFold(app.id, name) }) &&
			!slices.Contains(others, name) {
			others = append(others, name)
		}
	}
	slices.SortFunc(others, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return others, nil
}

// parseSnaps leaves out the parts that other Snaps are built on, which its last column marks.
func parseSnaps(text string) []string {
	var names []string
	for i, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if i == 0 || len(fields) < 6 || strings.Contains(fields[len(fields)-1], "base") || strings.HasPrefix(fields[len(fields)-1], "snapd") ||
			strings.HasPrefix(fields[0], "gnome-") || strings.HasPrefix(fields[0], "gtk-") || strings.HasPrefix(fields[0], "mesa-") ||
			slices.Contains([]string{"core", "snapd", "bare", "snapd-desktop-integration", "firmware-updater", "snap-store", "desktop-security-center", "prompting-client"}, fields[0]) {
			continue
		}
		names = append(names, fields[0]+" (Snap)")
	}
	return names
}
