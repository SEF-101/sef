package cmd

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestEveryCommandIsInTheMenu(t *testing.T) {
	groupCommands(rootCmd)
	for _, c := range rootCmd.Commands() {
		if c.Name() != "help" && c.Name() != "completion" && c.GroupID == "" && !c.Hidden {
			t.Errorf("sef %s isn't in commandGroups", c.Name())
		}
	}
	names := 0
	for _, g := range commandGroups {
		names += len(g.commands)
	}
	if m := newMenu(rootCmd); len(m.items) != names {
		t.Errorf("the menu has %d of %d", len(m.items), names)
	}
}

func TestMenuKeys(t *testing.T) {
	groupCommands(rootCmd)
	press := func(m menu, keys ...string) menu {
		for _, key := range keys {
			msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
			switch key {
			case "down":
				msg = tea.KeyMsg{Type: tea.KeyDown}
			case "up":
				msg = tea.KeyMsg{Type: tea.KeyUp}
			case "enter":
				msg = tea.KeyMsg{Type: tea.KeyEnter}
			case "esc":
				msg = tea.KeyMsg{Type: tea.KeyEsc}
			case "backspace":
				msg = tea.KeyMsg{Type: tea.KeyBackspace}
			}
			next, _ := m.Update(msg)
			m = next.(menu)
		}
		return m
	}
	m := press(newMenu(rootCmd), "up", "down", "down", "down", "down", "enter")
	if !m.done || m.shown()[m.at].Name() != "specs" {
		t.Errorf("landed on %s", m.shown()[m.at].Name())
	}
	m = press(newMenu(rootCmd), "down", "w", "i", "p")
	if m.shown()[m.at].Name() != "wipe" {
		t.Errorf("typing wip gave %s", m.shown()[m.at].Name())
	}
	m = press(m, "z", "enter")
	if m.done || !strings.Contains(m.View(), "Nothing matches") {
		t.Error("picked something that isn't there")
	}
	if m = press(m, "backspace", "esc"); m.quit || len(m.shown()) != len(m.items) {
		t.Error("the first Esc should clear the search")
	}
	if m = press(m, "esc"); !m.quit {
		t.Error("the second Esc should leave")
	}

	// It has to fit any window, with the arrow in view.
	for _, height := range []int{10, 24, 60} {
		m := newMenu(rootCmd)
		m.width, m.height = 60, height
		for range m.items {
			lines := strings.Split(m.View(), "\n")
			if len(lines) > height || !strings.Contains(m.View(), "> "+m.items[m.at].Name()) {
				t.Fatalf("%d lines in a window of %d, on %s", len(lines), height, m.items[m.at].Name())
			}
			m = press(m, "down")
		}
	}
}

func TestSplitPaths(t *testing.T) {
	for _, c := range []struct {
		text    string
		windows bool
		want    []string
	}{
		{`/a/My\ Trip.mov /b.jpg ` + "\n", false, []string{"/a/My Trip.mov", "/b.jpg"}},
		{`'/a/Pat'\''s.mov'`, false, []string{"/a/Pat's.mov"}},
		{`"C:\My Files\a.heic" C:\Pat's\b.heic` + "\r\n", true, []string{`C:\My Files\a.heic`, `C:\Pat's\b.heic`}},
		{" \n", false, nil},
	} {
		if got := splitPaths(c.text, c.windows); !slices.Equal(got, c.want) {
			t.Errorf("%s gave %q", c.text, got)
		}
	}
}
