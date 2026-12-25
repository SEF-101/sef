package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestProgressParts(t *testing.T) {
	for _, test := range []struct {
		total, done int64
		columns     int
		full, empty int
		text        string
	}{
		{1000, 0, 80, 0, 30, "0%"},
		{1000, 500, 80, 15, 15, "50%"},
		{1000, 999, 80, 29, 1, "99%"},
		{1000, 1000, 80, 30, 0, "100%"},
		{1000, 2000, 80, 30, 0, "100%"}, // more than the server promised
		{1000, 500, 20, 0, 0, "50%"},    // no room for a bar
		{-1, 500, 80, 0, 0, Size(500)},  // unknown size
	} {
		p := &Progress{label: "Downloading", total: test.total, done: test.done, columns: test.columns}
		full, empty, rest := p.parts()
		if utf8.RuneCountInString(full) != test.full || utf8.RuneCountInString(empty) != test.empty || !strings.Contains(rest, test.text) {
			t.Errorf("%+v: got %q %q %q", test, full, empty, rest)
		}
		if width := utf8.RuneCountInString(p.label + full + empty + rest); width+2 >= test.columns {
			t.Errorf("%+v: %d characters would wrap", test, width)
		}
	}
}

func TestProgressStaysOutOfFiles(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	p := NewProgress(file, "Downloading", 10)
	p.Write(make([]byte, 10))
	p.Close()
	if info, err := file.Stat(); err != nil || info.Size() != 0 {
		t.Fatalf("wrote %d bytes, %v", info.Size(), err)
	}
}
