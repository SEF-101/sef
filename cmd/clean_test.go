package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFindStaleModules(t *testing.T) {
	root := t.TempDir()
	old := time.Now().AddDate(0, 0, -60)
	write := func(name string, when time.Time) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	write("stale/package.json", old)
	write("stale/node_modules/a/index.js", time.Now())
	write("active/package.json", old)
	write("active/src/deep/main.js", time.Now())
	write("active/node_modules/a/index.js", old)
	write("no-package/node_modules/a/index.js", old)

	found, err := findStaleModules(root, time.Now().AddDate(0, 0, -30))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "stale", "node_modules")
	if len(found) != 1 || found[0].path != want || found[0].size != 5 {
		t.Fatalf("got %+v, want only %s at 5 bytes", found, want)
	}
}
