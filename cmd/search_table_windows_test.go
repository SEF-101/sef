package cmd

import (
	"slices"
	"testing"
)

func TestFileTable(t *testing.T) {
	// Files can come before their folder, and some belong to nothing.
	table := fileTable{{40, 30, "budget.xlsx", false}, {5, 5, ".", true}, {30, 20, "Taxes", true}, {20, 5, "Work", true},
		{50, 99, "lost", false}, {60, 61, "circle", true}, {61, 60, "circle", true}}
	l := &fileList{}
	table.addTo(l, `D:\`)
	l.finish()
	var paths []string
	for id := range l.parents {
		paths = append(paths, l.path(uint32(id)))
	}
	if want := []string{`D:\`, `D:\Work`, `D:\Work\Taxes`, `D:\Work\Taxes\budget.xlsx`}; !slices.Equal(paths, want) {
		t.Errorf("got %q", paths)
	}
	for _, page := range [][]byte{make([]byte, 10), make([]byte, 64)} {
		if _, err := parseTablePage(nil, page); err == nil {
			t.Error("trusted a damaged table")
		}
	}
}
