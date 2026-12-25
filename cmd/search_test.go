package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func madeList(t *testing.T, names ...string) (*fileList, string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		writeFile(t, filepath.Join(dir, name), "x")
	}
	list, err := scanFiles(t.Context(), []string{dir}, map[string]bool{filepath.Join(dir, "skipped"): true}, &atomic.Int64{})
	if err != nil {
		t.Fatal(err)
	}
	return list, dir
}

func TestFindFiles(t *testing.T) {
	list, dir := madeList(t, "Taxes/Budget 2026.xlsx", "Taxes/old budget.xlsx", "Work/budget.xlsx", "Work/mybudgets.txt", "node_modules/budget.js",
		"Photos/José.jpg", "Photos/Jose\u0301 2.jpg", "Photos/IMG_1.HEIC", "a.tar.gz", "skipped/budget.doc", ".hidden/budget")
	find := func(query string) string {
		ids, total := list.find(query, 100)
		if total != len(ids) {
			t.Errorf("%s: %d of %d", query, len(ids), total)
		}
		var names []string
		for _, id := range ids {
			rel, err := filepath.Rel(dir, list.path(id))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(list.path(id)); err != nil {
				t.Error(err)
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return strings.Join(names, ", ")
	}
	for query, want := range map[string]string{
		"budget":        "Work/budget.xlsx, Taxes/Budget 2026.xlsx, Taxes/old budget.xlsx, Work/mybudgets.txt, .hidden/budget, node_modules/budget.js",
		"BUDGET taxes":  "Taxes/Budget 2026.xlsx, Taxes/old budget.xlsx",
		"taxes/old":     "Taxes/old budget.xlsx",
		"budget budget": "Work/budget.xlsx, Taxes/Budget 2026.xlsx, Taxes/old budget.xlsx, Work/mybudgets.txt, .hidden/budget, node_modules/budget.js",
		"josé":          "Photos/José.jpg, Photos/Jose\u0301 2.jpg",
		"*.heic":        "Photos/IMG_1.HEIC",
		"img_?.heic":    "Photos/IMG_1.HEIC",
		"*.gz":          "a.tar.gz",
		"skipped":       "skipped",
		"nothing":       "",
		" ":             "",
	} {
		got := find(query)
		if query == "budget budget" { // the order isn't the point
			a, b := strings.Split(got, ", "), strings.Split(want, ", ")
			slices.Sort(a)
			slices.Sort(b)
			got, want = strings.Join(a, ", "), strings.Join(b, ", ")
		}
		if got != want {
			t.Errorf("%q\n got %s\nwant %s", query, got, want)
		}
	}
	if ids, total := list.find("*", 3); len(ids) != 3 || total != len(list.parents)-1 {
		t.Errorf("* gave %d of %d", len(ids), total)
	}
}

func TestSavedList(t *testing.T) {
	list, _ := madeList(t, "one/two.txt", "three.txt")
	path := filepath.Join(t.TempDir(), "sef", "files.list")
	if err := list.save(path); err != nil {
		t.Fatal(err)
	}
	again, err := loadFiles(path)
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := again.find("two", 5); len(ids) != 1 || again.path(ids[0]) != list.path(ids[0]) {
		t.Error("the saved list is different")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, data[:len(data)-1], append(slices.Clone(data), 1), []byte("something else entirely")} {
		if err := os.WriteFile(path, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadFiles(path); err == nil {
			t.Errorf("trusted a damaged list of %d bytes", len(bad))
		}
	}
	for at := len(listMark); at < len(data); at++ { // no damage may crash it
		bad := slices.Clone(data)
		bad[at] ^= 0xFF
		os.WriteFile(path, bad, 0o600)
		if l, err := loadFiles(path); err == nil {
			for id := range l.parents {
				l.path(uint32(id))
			}
		}
	}
}

func TestFinderScreen(t *testing.T) {
	odd := "odd\x1b[31mbudget"
	if runtime.GOOS == "windows" { // it doesn't allow such names
		odd = "odd budget"
	}
	list, _ := madeList(t, "Work/budget with a very long name that goes on and on and on.xlsx", "Work/budget.xlsx", odd)
	var m tea.Model = finder{searcher: searcher{ctx: t.Context(), seen: &atomic.Int64{}}}
	m, _ = m.Update(scannedList{list, nil})
	send := func(msg tea.Msg) {
		var cmd tea.Cmd
		if m, cmd = m.Update(msg); cmd != nil {
			if news, ok := cmd().(foundFiles); ok {
				m, _ = m.Update(news)
			}
		}
	}
	for _, r := range "budget" {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	for _, size := range [][2]int{{120, 30}, {80, 24}, {40, 8}, {25, 4}} {
		send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) > size[1] || strings.Contains(view, "\x1b") {
			t.Errorf("%v gave %d lines:\n%q", size, len(lines), view)
		}
		for _, line := range lines {
			if len([]rune(line)) > size[0] {
				t.Errorf("%v: too wide: %q", size, line)
			}
		}
	}
	send(tea.WindowSizeMsg{Width: 100, Height: 20})
	mustContain(t, m.View(), "Search: budget", "3 found", "> budget.xlsx")
	send(tea.KeyMsg{Type: tea.KeyDown})
	mustNotContain(t, m.View(), "> budget.xlsx")
	send(tea.KeyMsg{Type: tea.KeyEsc})
	mustContain(t, m.View(), "files and folders")
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if m.View() != "" {
		t.Error("the second Esc should leave")
	}
}
