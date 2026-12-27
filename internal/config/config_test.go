package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateAndLoad(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AppData", filepath.Join(home, "AppData"))

	if cfg, err := Load(); err != nil || cfg.StaleDays != 30 {
		t.Fatalf("defaults = %+v, %v", cfg, err)
	}
	path, created, err := Create()
	if err != nil || !created {
		t.Fatalf("Create = %v, %v", created, err)
	}
	if err := os.WriteFile(path, []byte(`{"project_dirs": ["~/code"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, created, err = Create(); err != nil || created {
		t.Fatalf("second Create = %v, %v; it must not replace the file", created, err)
	}
	cfg, err := Load()
	if err != nil || len(cfg.ProjectDirs) != 1 || cfg.ProjectDirs[0] != filepath.Join(home, "code") {
		t.Fatalf("Load = %+v, %v", cfg, err)
	}
	// Saving a bundle must keep everything else as it was typed.
	if err := os.WriteFile(path, []byte(`{"project_dirs": ["~/code"], "stale_days": 7, "later": {"x": 1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, apps := range map[string][]string{"office": {"chrome", "zoom"}, "games": {"steam"}} {
		if err := SaveBundle(name, apps); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveBundle("games", nil); err != nil {
		t.Fatal(err)
	}
	if err := SaveComputer("office", Computer{"3c:22:fb:01:02:03", "192.168.1.20"}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(SaveComputer("old", Computer{}), ForgetComputer("old")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{`"~/code"`, `"stale_days": 7`, `"later"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("saving a bundle lost %s:\n%s", want, data)
		}
	}
	if cfg, err := Load(); err != nil || len(cfg.Bundles) != 1 || len(cfg.Bundles["office"]) != 2 {
		t.Errorf("bundles = %v, %v", cfg.Bundles, err)
	} else if len(cfg.Computers) != 1 || cfg.Computers["office"].Address != "192.168.1.20" {
		t.Errorf("computers = %v", cfg.Computers)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "config-*")); len(left) > 0 {
		t.Errorf("left behind %v", left)
	}
	for _, bad := range []string{`{"project_dirs": ["code"]}`, `{"stale_days": 0}`, `{`} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil {
			t.Errorf("Load accepted %s", bad)
		}
	}
}
