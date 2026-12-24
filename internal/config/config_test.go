package config

import (
	"os"
	"path/filepath"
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
	for _, bad := range []string{`{"project_dirs": ["code"]}`, `{"stale_days": 0}`, `{`} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil {
			t.Errorf("Load accepted %s", bad)
		}
	}
}
