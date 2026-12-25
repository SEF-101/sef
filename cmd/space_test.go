package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSpace(t *testing.T) {
	home := t.TempDir()
	big := strings.Repeat("x", 400_000)
	small := strings.Repeat("x", 100_000)
	writeFile(t, filepath.Join(home, "Movies", "trip", "beach.mov"), big)
	writeFile(t, filepath.Join(home, "Movies", "short.mov"), small)
	writeFile(t, filepath.Join(home, "notes.txt"), small)
	// Counted, but never named as files to look at.
	writeFile(t, filepath.Join(home, "NTUSER.DAT"), big)
	writeFile(t, filepath.Join(home, "Library", "app.db"), big+big)
	writeFile(t, filepath.Join(home, "Pictures", "Photos.photoslibrary", "1.heic"), big)
	writeFile(t, filepath.Join(home, "site", "node_modules", "big.js"), small)
	if err := os.Link(filepath.Join(home, "notes.txt"), filepath.Join(home, "same-notes.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "Movies"), filepath.Join(home, "shortcut")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}

	s := newScanner(t.Context(), home)
	items, err := s.look(home, true)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range s.biggest {
		files = append(files, filepath.Base(f.path))
	}
	got := strings.Join(files, " ")
	if !strings.HasPrefix(got, "beach.mov ") || strings.Contains(got, "app.db") || strings.Contains(got, "NTUSER") || strings.Contains(got, "heic") || strings.Contains(got, "big.js") {
		t.Errorf("biggest files are %q", got)
	}

	total := sumUp("", items).size
	want := int64(2_300_000)
	if runtime.GOOS == "windows" {
		want += 100_000 // names of the same file are counted separately there
	}
	// Disks hand out space in blocks, so sizes are a little over.
	if total < want || total > want+100_000 {
		t.Errorf("total is %d, want about %d", total, want)
	}

	var out strings.Builder
	printSpace(&out, items, s.biggest, home, false)
	text := out.String()
	mustContain(t, text, "Library", "(app.db", "(trip", "total")
	mustNotContain(t, text, "shortcut")
	if strings.Index(text, "Library") > strings.Index(text, "Movies") {
		t.Errorf("not biggest first:\n%s", text)
	}
}

func TestSpaceListsOnlyTheBiggest(t *testing.T) {
	home := t.TempDir()
	for i := range spaceRows + 3 {
		writeFile(t, filepath.Join(home, string(rune('a'+i))), strings.Repeat("x", (i+1)*10_000))
	}
	s := newScanner(t.Context(), home)
	items, err := s.look(home, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.biggest) != spaceRows || filepath.Base(s.biggest[0].path) != "m" {
		t.Errorf("biggest files are %+v", s.biggest)
	}
	var out strings.Builder
	printSpace(&out, items, nil, home, false)
	mustContain(t, out.String(), "3 smaller items")
	mustNotContain(t, out.String(), "look inside")
}

func TestIsYours(t *testing.T) {
	home := t.TempDir()
	s := newScanner(t.Context(), home)
	for path, want := range map[string]bool{
		".":                             true,
		"Downloads/old":                 true,
		"Library/Caches/thing":          false,
		"Pictures/Mine.photoslibrary/a": false,
		"code/node_modules/a":           false,
	} {
		if got := s.isYours(filepath.Join(home, path)); got != want {
			t.Errorf("isYours(%s) = %v, want %v", path, got, want)
		}
	}
	for _, dir := range systemFolders() {
		if s.isYours(filepath.Join(dir, "thing")) {
			t.Errorf("files in %s are not yours", dir)
		}
	}
}
