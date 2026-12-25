package cmd

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestMacLeftovers(t *testing.T) {
	home := t.TempDir()
	library := filepath.Join(home, "Library")
	want := []string{"Application Support/Pretend/data", "Caches/com.sef.pretend/x", "Group Containers/ABC.com.sef.pretend/x",
		"LaunchAgents/com.sef.pretend.helper.plist", "Preferences/com.sef.pretend.plist"}
	for _, path := range slices.Concat(want, []string{"Application Support/Pretend Pro/data", "Caches/com.sef.pretender/x",
		"Preferences/com.sef.plist", "Preferences/Pretend.plist", "Group Containers/ABC.com.sef.other/x"}) {
		writeFile(t, filepath.Join(library, path), "x")
	}
	got := macLeftovers(home, "com.sef.pretend", "Pretend")
	if len(got) != len(want) {
		t.Errorf("got %q", got)
	}
	for _, path := range want {
		full := filepath.Join(library, path)
		if !slices.Contains(got, full) && !slices.Contains(got, filepath.Dir(full)) {
			t.Errorf("missed %s", path)
		}
	}
	if got := macLeftovers(home, "", "Pretend Pro"); len(got) != 1 {
		t.Errorf("got %q for the other app", got)
	}
	writeFile(t, filepath.Join(library, "Caches/Maker/Browser/x"), "x")
	if got := macLeftovers(home, "", "Maker Browser"); len(got) != 1 || filepath.Base(got[0]) != "Browser" {
		t.Errorf("got %q inside the maker's folder", got)
	}
	if got := macLeftovers(home, "", "Nothing"); len(got) != 0 {
		t.Errorf("an app without an ID matched %q", got)
	}
}

func TestParseCaskApps(t *testing.T) {
	got, err := parseCaskApps(`{"casks":[{"token":"obs","artifacts":[{"zap":[{"trash":"x"}]},{"app":["OBS.app"]}]},
		{"token":"odd","artifacts":[{"app":["Long Name.app",{"target":"Short.app"}]}]},{"token":"zoom","artifacts":[{"pkg":["zoom.pkg"]}]}]}`)
	if err != nil || got["OBS"] != "obs" || got["Short"] != "odd" || got["zoom.us"] != "zoom" {
		t.Errorf("got %v, %v", got, err)
	}
}
