package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestTidyAndUndo(t *testing.T) {
	dir, journal := t.TempDir(), filepath.Join(t.TempDir(), "sef", "tidy.json")
	files := []string{"a.jpg", "b.PDF", "song.mp3", "big.zip", "big.zip.crdownload", "strange.xyz", "noext", ".hidden.jpg", "folder/c.jpg", "Pictures/a.jpg"}
	for _, name := range files {
		writeFile(t, filepath.Join(dir, name), name)
	}
	run, left, err := planTidy(dir)
	if err != nil || len(run.Moves) != 3 || left != 4 || len(run.Made) != 2 {
		t.Fatalf("%d moves, %d left, made %v, %v", len(run.Moves), left, run.Made, err)
	}
	var out strings.Builder
	if err := doTidy(&out, journal, run); err != nil {
		t.Fatal(err)
	}
	has := func(name, want string) {
		t.Helper()
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Errorf("%s has %q, %v", name, data, err)
		}
	}
	has("Pictures/a.jpg", "Pictures/a.jpg") // the one that was there first
	has("Pictures/a 2.jpg", "a.jpg")
	has("Documents/b.PDF", "b.PDF")
	has("big.zip", "big.zip")

	// Something new under an old name must survive the undo.
	writeFile(t, filepath.Join(dir, "b.PDF"), "newer")
	if err := undoTidy(strings.NewReader(""), &out, journal, false, true); err == nil {
		t.Error("undo should say it couldn't put b.PDF back")
	}
	has("b.PDF", "newer")
	has("Documents/b.PDF", "b.PDF")
	os.Remove(filepath.Join(dir, "b.PDF"))
	if err := undoTidy(strings.NewReader("yes\n"), &out, journal, false, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		has(name, name)
	}
	if _, err := os.Stat(filepath.Join(dir, "Documents")); !os.IsNotExist(err) {
		t.Error("left an empty folder")
	}
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Error("left the record")
	}
}

func TestCanTidy(t *testing.T) {
	home := t.TempDir()
	for _, path := range []string{"Desktop/x.jpg", "code/go.mod", "code/sub/x.jpg", "repo/.git/x", "Library/x", ".config/x"} {
		writeFile(t, filepath.Join(home, path), "x")
	}
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	if err := canTidy(cmd, home, filepath.Join(home, "Desktop")); err != nil {
		t.Error(err)
	}
	bad := []string{home, filepath.Dir(home), filepath.Join(home, "code"), filepath.Join(home, "code/sub"), filepath.Join(home, "repo"),
		filepath.Join(home, "Library"), filepath.Join(home, ".config"), filepath.Join(home, "missing")}
	if runtime.GOOS != "windows" {
		link := filepath.Join(home, "Desktop/link")
		if err := os.Symlink("/usr", link); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, link)
	}
	for _, dir := range bad {
		if canTidy(cmd, home, dir) == nil {
			t.Errorf("would tidy %s", dir)
		}
	}
}

func TestTidyKindsAppearOnce(t *testing.T) {
	var seen []string
	for _, f := range tidyFolders {
		for _, kind := range f.kinds {
			if slices.Contains(seen, kind) {
				t.Errorf("%s is listed twice", kind)
			}
			seen = append(seen, kind)
		}
	}
}
