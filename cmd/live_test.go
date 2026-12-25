package cmd

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFastest(t *testing.T) {
	before := map[string]flow{"wifi": {100, 100}, "vpn": {0, 0}, "reset": {900, 900}}
	after := map[string]flow{"wifi": {300, 200}, "vpn": {180, 90}, "reset": {5, 5}, "new": {9999, 0}}
	if in, out := fastest(before, after, 2); in != 100 || out != 50 {
		t.Errorf("got %v and %v", in, out)
	}
}

func TestGraph(t *testing.T) {
	if got := graph([]float64{0, 50, 100, 200}, 100, 5, 1); got[0] != " ▁▅██" {
		t.Errorf("got %q", got)
	}
	if got := graph([]float64{0, 75}, 100, 2, 2); got[0] != " ▅" || got[1] != "▁█" {
		t.Errorf("got %q", got)
	}
}

func TestLiveFitsTheWindow(t *testing.T) {
	var m tea.Model = live{ctx: t.Context(), meter: &meter{}}
	m, _ = m.Update(newApps{{"Browser", 40, 5e9}, {"A name that is much too long to fit on one line", 4, 5e6}})
	for _, size := range [][2]int{{80, 24}, {200, 60}, {30, 10}, {20, 5}} {
		m, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m, _ = m.Update(newReading{reading: reading{cpu: 43, memoryUsed: 5, memory: 10, down: 3e6}})
		lines := strings.Split(m.View(), "\n")
		if len(lines) > size[1] || !strings.Contains(m.View(), "43%") {
			t.Errorf("%v gave %d lines:\n%s", size, len(lines), m.View())
		}
		for _, line := range lines {
			if len([]rune(line)) > size[0] {
				t.Errorf("%v: too wide: %q", size, line)
			}
		}
	}
	if m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}); m.View() != "" {
		t.Error("Esc should leave")
	}
}
