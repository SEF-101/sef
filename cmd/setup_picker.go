package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	_ "github.com/SEF-101/sef/internal/quiet" // keeps Bubble Tea from slowing down every command
	"github.com/SEF-101/sef/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

// cellWidth fits the longest name and its checkbox.
const cellWidth = 24

// picker is the checklist of apps.
type picker struct {
	apps          []setupApp
	has           map[string]bool // already installed
	ticked        map[string]bool
	at            int // the app the arrow is on
	width, height int
	done, quit    bool
	paint         ui.Painter
	verb          string // what Enter does: install or save
}

func pickApps(ctx context.Context, apps []setupApp, has map[string]bool, verb string) ([]setupApp, error) {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return nil, errors.New("the checklist needs a terminal. Name the apps instead, such as chrome zoom. See them all with: sef setup --list")
	}
	p := picker{apps: apps, has: has, ticked: map[string]bool{}, width: 80, height: 24, paint: ui.NewPainter(os.Stdout), verb: verb}
	end, err := tea.NewProgram(p, tea.WithAltScreen(), tea.WithContext(ctx)).Run()
	if err != nil {
		return nil, err
	}
	p = end.(picker)
	if p.quit {
		return nil, errors.New("canceled, so nothing was changed")
	}
	return p.picked(), nil
}

func (p picker) picked() []setupApp {
	var picked []setupApp
	for _, app := range p.apps {
		if p.ticked[app.id] {
			picked = append(picked, app)
		}
	}
	return picked
}

func (p picker) Init() tea.Cmd { return nil }

func (p picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			p.quit = true
			return p, tea.Quit
		case "enter":
			p.done = true
			return p, tea.Quit
		case " ", "x":
			if app := p.apps[p.at]; !p.has[app.id] {
				p.ticked[app.id] = !p.ticked[app.id]
			}
		case "left", "h":
			p.at = max(0, p.at-1)
		case "right", "l":
			p.at = min(len(p.apps)-1, p.at+1)
		case "up", "k":
			p.at = p.vertical(-1)
		case "down", "j":
			p.at = p.vertical(1)
		}
	}
	return p, nil
}

// pickerLine is a group's title or a row of apps, as positions in the list.
type pickerLine struct {
	title string
	apps  []int
}

func (p picker) lines() []pickerLine {
	columns := max(1, p.width/cellWidth)
	var lines []pickerLine
	group := ""
	for i, app := range p.apps {
		if app.group != group {
			group = app.group
			lines = append(lines, pickerLine{title: group}, pickerLine{})
		}
		last := &lines[len(lines)-1]
		if len(last.apps) == columns {
			lines = append(lines, pickerLine{})
			last = &lines[len(lines)-1]
		}
		last.apps = append(last.apps, i)
	}
	return lines
}

// find returns the line and column the arrow is on.
func (p picker) find(lines []pickerLine) (line, column int) {
	for l, row := range lines {
		for c, i := range row.apps {
			if i == p.at {
				return l, c
			}
		}
	}
	return 0, 0
}

func (p picker) vertical(step int) int {
	lines := p.lines()
	line, column := p.find(lines)
	for l := line + step; l >= 0 && l < len(lines); l += step {
		if row := lines[l].apps; len(row) > 0 {
			return row[min(column, len(row)-1)]
		}
	}
	return p.at
}

func (p picker) View() string {
	if p.done || p.quit {
		return ""
	}
	const blue = "#3B82F6"
	lines := p.lines()
	at, _ := p.find(lines)
	// Three lines are for the title and the keys. The rest scrolls with the arrow.
	room := max(3, p.height-4)
	top := min(max(0, at-room/2), max(0, len(lines)-room))

	var b strings.Builder
	fmt.Fprintf(&b, "Pick apps to %s. %d picked.\n\n", p.verb, len(p.picked()))
	for _, line := range lines[top:min(len(lines), top+room)] {
		if line.title != "" {
			b.WriteString(p.paint.Text(blue, line.title))
		}
		for _, i := range line.apps {
			app := p.apps[i]
			box := "[ ]"
			switch {
			case p.has[app.id]:
				box = " ✓ "
			case p.ticked[app.id]:
				box = "[x]"
			}
			arrow := " "
			if i == p.at {
				arrow = ">"
			}
			cell := arrow + box + " " + app.name
			pad := strings.Repeat(" ", max(0, cellWidth-utf8.RuneCountInString(cell)))
			if i == p.at || p.ticked[app.id] {
				cell = p.paint.Text(blue, cell)
			}
			b.WriteString(cell + pad)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\nArrows move   Space ticks   Enter %ss   Esc cancels", p.verb)
	if len(p.has) > 0 {
		b.WriteString("   ✓ already here")
	}
	return b.String()
}
