package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// otherApps are the ones that sef setup can't install. Apps that come with macOS live
// somewhere else, so they aren't listed.
func otherApps(known []setupApp) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var others []string
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return others, err
		}
		for _, entry := range entries {
			name, isApp := strings.CutSuffix(entry.Name(), ".app")
			path := filepath.Join(dir, entry.Name())
			if !isApp {
				// Some apps come in a folder of their own.
				inside, _ := filepath.Glob(filepath.Join(path, "*.app"))
				if len(inside) == 0 || name == "Utilities" {
					continue
				}
			}
			name = strings.TrimSuffix(name, ".localized")
			if name == "Safari" || strings.Contains(name, "Uninstall") || isKnownApp(name, known) || slices.Contains(others, name) {
				continue
			}
			if _, err := os.Stat(filepath.Join(path, "Contents/_MASReceipt")); err == nil {
				name += " (App Store)"
			}
			others = append(others, name)
		}
	}
	slices.SortFunc(others, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return others, nil
}
