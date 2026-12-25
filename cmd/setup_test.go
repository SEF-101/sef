package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSetupAppsMakeSense(t *testing.T) {
	seen := map[string]bool{}
	closed := map[string]bool{}
	group := ""
	for _, app := range setupApps {
		if seen[app.id] || app.id == "" || app.name == "" || app.brew == "" && app.winget == "" && app.linux == "" {
			t.Errorf("%+v is incomplete or listed twice", app)
		}
		seen[app.id] = true
		if app.brew != "" && (app.bundle == "") == (app.command == "") {
			t.Errorf("%s needs a bundle or a command, not both", app.id)
		}
		if len([]rune(app.name)) > cellWidth-6 {
			t.Errorf("%s is too long for the checklist", app.name)
		}
		if app.group != group {
			if closed[app.group] {
				t.Errorf("%s is away from the rest of %s", app.id, app.group)
			}
			closed[group], group = true, app.group
		}
	}
}

func TestFindApps(t *testing.T) {
	if len(availableApps()) == 0 {
		t.Skip("no apps for this system")
	}
	found, err := findApps([]string{"Chrome", "google chrome", "vlc"})
	if err != nil || appNames(found) != "Google Chrome, VLC" {
		t.Errorf("got %s, %v", appNames(found), err)
	}
	if _, err := findApps([]string{"chrome", "nonsense"}); err == nil || !strings.Contains(err.Error(), "nonsense") {
		t.Errorf("got %v", err)
	}
}

func TestInstallApps(t *testing.T) {
	apps := []setupApp{{id: "a", name: "App A"}, {id: "b", name: "App B"}, {id: "c", name: "App C"}}
	var out strings.Builder
	err := installApps(t.Context(), &out, apps[1:], apps, func(_ context.Context, app setupApp) error {
		if app.id == "b" {
			return errors.New("no room")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "App B") || strings.Contains(err.Error(), "App C") {
		t.Errorf("got %v", err)
	}
	mustContain(t, out.String(), "no room", "Installed 1 of 2", "sef setup a b c")
}

func TestPicker(t *testing.T) {
	apps := []setupApp{
		{id: "a", name: "A", group: "One"}, {id: "b", name: "B", group: "One"}, {id: "c", name: "C", group: "One"},
		{id: "d", name: "D", group: "Two"}, {id: "e", name: "E", group: "Two"},
	}
	press := func(p picker, keys ...string) picker {
		for _, key := range keys {
			msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
			switch key {
			case "down":
				msg = tea.KeyMsg{Type: tea.KeyDown}
			case "up":
				msg = tea.KeyMsg{Type: tea.KeyUp}
			case "right":
				msg = tea.KeyMsg{Type: tea.KeyRight}
			case "enter":
				msg = tea.KeyMsg{Type: tea.KeyEnter}
			}
			next, _ := p.Update(msg)
			p = next.(picker)
		}
		return p
	}
	fresh := func() picker {
		// Two columns: A B / C, then D E.
		return picker{apps: apps, has: map[string]bool{"b": true}, ticked: map[string]bool{}, width: 2 * cellWidth, height: 20, verb: "install"}
	}
	p := press(fresh(), " ", "right", " ", "down", " ", "down", "right", " ")
	// B is already installed, so it can't be ticked.
	if got := appNames(p.picked()); got != "A, C, E" {
		t.Errorf("picked %s", got)
	}
	mustContain(t, p.View(), "Pick apps to install. 3 picked", "[x] A", "✓  B", ">[x] E")
	if p = press(p, "up", "up", "up", "up"); p.at != 0 {
		t.Errorf("up from the top row went to %d", p.at)
	}
	if p = press(p, "enter"); !p.done || p.View() != "" {
		t.Error("enter should finish")
	}
	if p = press(fresh(), "q"); !p.quit {
		t.Error("q should cancel")
	}

	// The arrow stays in view on a small screen.
	small := picker{apps: setupApps, has: map[string]bool{}, ticked: map[string]bool{}, width: 30, height: 12}
	for range len(setupApps) {
		if view := small.View(); !strings.Contains(view, ">[ ]") || strings.Count(view, "\n")+1 > small.height {
			t.Fatalf("app %d doesn't fit:\n%s", small.at, view)
		}
		small = press(small, "down")
	}
	if small.at != len(setupApps)-1 {
		t.Errorf("stopped at %d", small.at)
	}
}
