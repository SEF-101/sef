package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlacesExist catches pages that a new macOS renamed.
func TestPlacesExist(t *testing.T) {
	infos, err := filepath.Glob("/System/Library/ExtensionKit/Extensions/*.appex/Contents/Info.plist")
	if err != nil || len(infos) == 0 {
		t.Fatal("no settings pages found", err)
	}
	pages := map[string]bool{}
	for _, info := range infos {
		id, _ := exec.Command("plutil", "-extract", "CFBundleIdentifier", "raw", info).Output()
		pages[strings.TrimSpace(string(id))] = true
	}
	for name, target := range placeTargets {
		if page, ok := strings.CutPrefix(target, strings.TrimSuffix(settingsPage, "com.apple.")); ok {
			page, _, _ = strings.Cut(page, "?")
			if !pages[page] {
				t.Errorf("%s: this macOS has no page %s", name, page)
			}
		} else if _, err := os.Stat(target); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name := range placeTargets {
		if _, err := findPlace(places, name); err != nil {
			t.Error(err)
		}
	}
}

func TestMacRestartWays(t *testing.T) {
	for _, apple := range []bool{true, false} {
		for _, w := range macRestartWays(apple) {
			// An Apple chip needs the power button, which only works from off.
			if off := strings.Contains(w.shown, "shut down"); off != (apple && w.name != "normal") || off != strings.HasPrefix(w.ask, "Shut down") {
				t.Errorf("apple chip %v, %s: %s %s", apple, w.name, w.ask, w.shown)
			}
			if (len(w.steps) == 0) != (w.name == "normal") {
				t.Errorf("%s has %d steps", w.name, len(w.steps))
			}
		}
	}
}
