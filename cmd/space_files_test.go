package cmd

import (
	"bufio"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseNumbers(t *testing.T) {
	for text, want := range map[string][]int{
		"\n": nil, "1": {0}, "1 3, 5-6\r\n": {0, 2, 4, 5}, "2 2": {1},
	} {
		if got, bad := parseNumbers(text, 6); bad != "" || !reflect.DeepEqual(got, want) {
			t.Errorf("%q gave %v, %q; want %v", text, got, bad, want)
		}
	}
	for _, text := range []string{"0", "7", "all", "3-1", "1 -2", "1-9"} {
		if got, bad := parseNumbers(text, 6); bad == "" {
			t.Errorf("%q should be refused, gave %v", text, got)
		}
	}
}

func TestDuplicates(t *testing.T) {
	home := t.TempDir()
	same := strings.Repeat("x", 1_200_000)
	writeFile(t, filepath.Join(home, "a.mov"), same)
	writeFile(t, filepath.Join(home, "Movies", "b.mov"), same)
	writeFile(t, filepath.Join(home, "almost.mov"), same[1:]+"y") // same size and start
	writeFile(t, filepath.Join(home, "small.txt"), "x")
	writeFile(t, filepath.Join(home, "small copy.txt"), "x")
	writeFile(t, filepath.Join(home, "Library", "c.mov"), same)
	writeFile(t, filepath.Join(home, "code", "app", ".git", "HEAD"), "x")
	writeFile(t, filepath.Join(home, "code", "app", "images", "d.mov"), same)
	if err := os.Link(filepath.Join(home, "a.mov"), filepath.Join(home, "z-link.mov")); err != nil {
		t.Fatal(err)
	}
	s, err := personalFiles(t.Context(), home, home)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := duplicates(t.Context(), s.files)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || len(groups[0]) != 2 {
		t.Fatalf("got %+v, want one pair", groups)
	}
	if got := wholeGroup(groups[0], groups); got == "" {
		t.Error("picking every copy should be noticed")
	}
	if got := wholeGroup(groups[0][:1], groups); got != "" {
		t.Error("picking one of two copies is fine")
	}
	// Picking both copies is refused, then Enter leaves everything alone.
	var out strings.Builder
	moved, err := offerTrash(t.Context(), bufio.NewReader(strings.NewReader("1 2\n\n")), &out, groups[0], groups)
	if err != nil || len(moved) != 0 {
		t.Errorf("moved %v, %v", moved, err)
	}
	mustContain(t, out.String(), "Keep at least one", "Nothing was moved")

	if _, err := personalFiles(t.Context(), home, filepath.Join(home, "Library")); err == nil {
		t.Error("files that belong to apps should be refused")
	}
}

func TestOldFiles(t *testing.T) {
	now := time.Now()
	files := []spaceItem{{path: "new", changed: now}, {path: "old", changed: now.AddDate(-2, 0, 0)}}
	if old := oldFiles(files, now.AddDate(-1, 0, 0)); len(old) != 1 || old[0].path != "old" {
		t.Errorf("got %+v", old)
	}
}

func TestCompareSpace(t *testing.T) {
	const gb = int64(1e9)
	path := filepath.Join(t.TempDir(), "sef", "space.json")
	scan := func(movies, trips int64) []spaceItem {
		return []spaceItem{
			{path: "/h/Movies", size: movies, inside: []spaceItem{{path: "/h/Movies/trips", size: trips}}},
			{path: "/h/Music", size: 5 * gb},
		}
	}
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	run := func(items []spaceItem, unreadable int, days int) string {
		t.Helper()
		var out strings.Builder
		if err := compareSpace(&out, path, items, unreadable, "/h", start.AddDate(0, 0, days)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	mustContain(t, run(scan(10*gb, gb), 4, 0), "Next time")
	// All the growth was in trips, so that's what gets named.
	grew := run(scan(13*gb, 4*gb), 4, 2)
	mustContain(t, grew, "Grew since December 1", "+3.0 GB", "trips")
	mustNotContain(t, grew, "Music")
	// The first scan is still the one to compare with, until a week has passed.
	mustContain(t, run(scan(13*gb, 4*gb), 4, 8), "December 1", "+3.0 GB")
	mustContain(t, run(scan(13*gb, 4*gb), 4, 9), "Nothing grew much since December 9")
	mustNotContain(t, run(scan(90*gb, 4*gb), 0, 10), "Grew")
}
