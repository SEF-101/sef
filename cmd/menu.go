package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/SEF-101/sef/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

// commandGroups sorts the commands for the menu and the help. A test makes sure every
// command is in one, or hidden because it is part of another.
var commandGroups = []struct {
	title    string
	commands []string
}{
	{"Check", []string{"checkup", "live", "watch", "net", "specs", "score", "history"}},
	{"Fix and clean", []string{"tuneup", "secure", "repair", "clean", "space", "startup"}},
	{"Files", []string{"search", "convert", "shrink", "text", "transcribe", "tidy"}},
	{"Apps", []string{"setup", "upgrade", "remove"}},
	{"New or old computer", []string{"move", "wipe"}},
	{"Handy", []string{"open", "restart", "wake", "awake", "qr"}},
	{"SEF", []string{"brand", "config", "update", "uninstall"}},
}

// menuQuestions are for commands that can't do anything without being told more.
var menuQuestions = map[string]string{
	"convert":    "Which files? Drag them into this window, then press Enter: ",
	"shrink":     "Which files? Drag them into this window, then press Enter: ",
	"transcribe": "Which recordings? Drag them into this window, then press Enter: ",
	"qr":         "What should it open? Paste a link or type some text, then press Enter: ",
}

// groupCommands puts the commands in their groups, in order.
func groupCommands(root *cobra.Command) {
	for _, g := range commandGroups {
		if !root.ContainsGroup(g.title) {
			root.AddGroup(&cobra.Group{ID: g.title, Title: g.title + ":"})
		}
		for _, c := range root.Commands() {
			for _, name := range g.commands {
				if c.Name() == name {
					c.GroupID = g.title
				}
			}
		}
	}
}

// menu is the list that sef shows on its own.
type menu struct {
	items         []*cobra.Command
	at            int
	typed         string // narrows the list down
	width, height int
	done, quit    bool
	paint         ui.Painter
}

func newMenu(root *cobra.Command) menu {
	m := menu{width: 80, height: 24}
	for _, g := range commandGroups {
		for _, name := range g.commands {
			for _, c := range root.Commands() {
				if c.Name() == name {
					m.items = append(m.items, c)
				}
			}
		}
	}
	return m
}

// showMenu lets the person pick a command, and returns what to run. No arguments means
// they left without picking.
func showMenu(root *cobra.Command) ([]string, error) {
	m := newMenu(root)
	m.paint = ui.NewPainter(os.Stdout)
	end, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return nil, err
	}
	m = end.(menu)
	shown := m.shown()
	if m.quit || len(shown) == 0 {
		return nil, nil
	}
	args := []string{shown[m.at].Name()}
	if question := menuQuestions[args[0]]; question != "" {
		files, err := askFiles(os.Stdin, os.Stdout, question, runtime.GOOS == "windows")
		if err != nil {
			return nil, err
		}
		args = append(args, files...)
	}
	// Showing it teaches the shorter way.
	fmt.Printf("sef %s\n\n", args[0])
	return args, nil
}

func askFiles(in io.Reader, out io.Writer, question string, windows bool) ([]string, error) {
	fmt.Fprint(out, question)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		return nil, errors.New("no files were given")
	}
	files := splitPaths(answer, windows)
	if !strings.HasPrefix(question, "Which") { // it's text, not files
		files = strings.Fields(answer)
	}
	if len(files) == 0 {
		return nil, errors.New("no files were given")
	}
	return files, nil
}

// splitPaths reads files the way a terminal writes them when they're dragged in: with
// quotes, or with a backslash before each space. On Windows a backslash is just part of
// the path.
func splitPaths(text string, windows bool) []string {
	var paths []string
	var path strings.Builder
	var quote rune
	started, escaped := false, false
	for _, r := range strings.TrimSpace(text) {
		switch {
		case escaped:
			path.WriteRune(r)
			escaped = false
		case r == '\\' && !windows && quote != '\'':
			started, escaped = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\'' && !windows):
			started, quote = true, r
		case quote == 0 && (r == ' ' || r == '\t'):
			if started {
				paths = append(paths, path.String())
			}
			path.Reset()
			started = false
		default:
			started = true
			path.WriteRune(r)
		}
	}
	if started {
		paths = append(paths, path.String())
	}
	return paths
}

func (m menu) Init() tea.Cmd { return nil }

func (m menu) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.quit = true
			return m, tea.Quit
		case "esc":
			if m.typed == "" {
				m.quit = true
				return m, tea.Quit
			}
			m.typed, m.at = "", 0
		case "enter":
			if len(m.shown()) > 0 {
				m.done = true
				return m, tea.Quit
			}
		case "up":
			m.at = max(0, m.at-1)
		case "down":
			m.at = max(0, min(len(m.shown())-1, m.at+1))
		case "backspace":
			if m.typed != "" {
				_, size := utf8.DecodeLastRuneInString(m.typed)
				m.typed, m.at = m.typed[:len(m.typed)-size], 0
			}
		default:
			if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
				m.typed, m.at = m.typed+string(msg.Runes), 0
			}
		}
	}
	return m, nil
}

// shown are the commands that match what was typed, by name first.
func (m menu) shown() []*cobra.Command {
	typed := strings.ToLower(strings.TrimSpace(m.typed))
	if typed == "" {
		return m.items
	}
	var byName, byText []*cobra.Command
	for _, c := range m.items {
		if strings.HasPrefix(c.Name(), typed) {
			byName = append(byName, c)
		} else if strings.Contains(strings.ToLower(c.Name()+" "+c.Short), typed) {
			byText = append(byText, c)
		}
	}
	return append(byName, byText...)
}

func (m menu) View() string {
	if m.done || m.quit {
		return ""
	}
	const blue = "#3B82F6"
	shown := m.shown()
	var lines []string
	at := 0
	group := ""
	for i, c := range shown {
		// Titles only make sense while everything is in its place.
		if m.typed == "" && c.GroupID != group {
			group = c.GroupID
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, m.paint.Text(blue, group))
		}
		text := fmt.Sprintf("%-10s %s", c.Name(), c.Short)
		if room := m.width - 3; utf8.RuneCountInString(text) > room && room > 1 {
			text = string([]rune(text)[:room-1]) + "…"
		}
		if i == m.at {
			at = len(lines)
			lines = append(lines, m.paint.Text(blue, "> "+text))
		} else {
			lines = append(lines, "  "+text)
		}
	}
	if len(shown) == 0 {
		lines = append(lines, "Nothing matches. Press Esc to start over.")
	}
	// The title and the keys take four lines, and the rest scrolls with the arrow.
	room := max(3, m.height-4)
	top := min(max(0, at-room/2), max(0, len(lines)-room))
	head := "What do you want to do?"
	if m.typed != "" {
		head = "Looking for: " + m.typed
	}
	return head + "\n\n" + strings.Join(lines[top:min(len(lines), top+room)], "\n") +
		"\n\nArrows move   Enter runs it   Type to search   Esc leaves"
}

// wantsMenu is when someone typed just sef, in a terminal they can answer in.
func wantsMenu(args []string) bool {
	return len(args) == 0 && term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}
