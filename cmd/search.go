package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/SEF-101/sef/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

const (
	searchRows  = 200              // how many matches the screen lists
	searchFresh = 10 * time.Minute // how old the saved list can be without the screen
)

func init() {
	var in string
	var most int
	cmd := &cobra.Command{
		Use:   "search [words]...",
		Short: "Find any file or folder on the whole computer, as you type",
		Long: "Search the names of all files and folders on this computer, including other drives that\n" +
			"are plugged in. Results show up as you type. With words, print the matches instead.\n\n" +
			"Words can be parts of the name or of the folders around it, in any order. * stands for\n" +
			"anything, so *.pdf finds every PDF. It looks at names, not inside files.\n\n" +
			"The first time it lists every file, which can take a few minutes. After that it\n" +
			"starts right away and catches up in the background. The list stays on this computer.\n" +
			"Files your account can't see are left out" + searchNote,
		Example: "  sef search\n  sef search budget 2026\n  sef search \"*.psd\" --in ~/Documents",
		RunE: func(cmd *cobra.Command, args []string) error {
			s := searcher{ctx: cmd.Context(), roots: []string{}, seen: &atomic.Int64{}}
			if in != "" {
				dir, err := filepath.Abs(in)
				if err != nil {
					return err
				}
				if info, err := os.Stat(dir); err != nil {
					return err
				} else if !info.IsDir() {
					return fmt.Errorf("%s is a file, not a folder", dir)
				}
				s.roots = []string{dir}
				_, s.skip = searchDrives()
				delete(s.skip, dir)
			} else {
				dir, err := cacheDir()
				if err != nil {
					return err
				}
				s.saved = filepath.Join(dir, "files.list")
				s.roots, s.skip = searchDrives()
			}
			if len(args) > 0 {
				return printSearch(cmd.OutOrStdout(), s, strings.Join(args, " "), most)
			}
			if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
				return errors.New("say what to look for, such as: sef search budget")
			}
			_, err := tea.NewProgram(finder{searcher: s, width: 80, height: 24, paint: ui.NewPainter(os.Stdout)},
				tea.WithAltScreen(), tea.WithContext(cmd.Context())).Run()
			return err
		},
	}
	cmd.Flags().StringVar(&in, "in", "", "search only this folder")
	cmd.Flags().IntVarP(&most, "most", "m", 50, "how many matches to print")
	rootCmd.AddCommand(cmd)
}

// cacheDir holds what sef can make or download again. sef uninstall removes it.
func cacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	return filepath.Join(dir, "sef"), err
}

// searcher knows where to look, and where the list is kept.
type searcher struct {
	ctx   context.Context
	roots []string
	skip  map[string]bool
	saved string // empty when searching one folder
	seen  *atomic.Int64
}

func (s searcher) scan() (*fileList, error) {
	list, err := scanFiles(s.ctx, s.roots, s.skip, s.seen)
	if err == nil && s.saved != "" {
		// Without a saved list the next search is only slower.
		_ = list.save(s.saved)
	}
	return list, err
}

func printSearch(out io.Writer, s searcher, query string, most int) error {
	if most < 1 {
		return errors.New("--most needs to be at least 1")
	}
	var list *fileList
	if s.saved != "" {
		if old, err := loadFiles(s.saved); err == nil && time.Since(old.when) < searchFresh && time.Since(old.when) >= 0 {
			list = old
		}
	}
	if list == nil {
		if file, ok := out.(*os.File); ok && term.IsTerminal(file.Fd()) {
			fmt.Fprintf(out, "Listing every file. This can take a few minutes%s.\n\n", quickNote())
		}
		var err error
		if list, err = s.scan(); err != nil {
			return err
		}
	}
	found, total := list.find(query, most)
	for _, id := range found {
		path := list.path(id)
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) { // it went away since
			total--
			continue
		}
		fmt.Fprintln(out, path)
	}
	switch {
	case total == 0:
		fmt.Fprintf(out, "Nothing is called that. Looked at %s names.\n", commas(len(list.parents)))
	case total > most:
		fmt.Fprintf(out, "\nThe best %d of %s. Add a word to narrow it down, or see more with --most.\n", most, commas(total))
	default:
		fmt.Fprintf(out, "\n%s found.\n", commas(total))
	}
	return nil
}

func commas(n int) string {
	text := strconv.Itoa(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

// foundFile is a match with what the screen shows about it.
type foundFile struct {
	path    string
	folder  bool
	size    int64
	changed time.Time
}

// finder is the screen that searches as you type.
type finder struct {
	searcher
	list          *fileList
	fresh         bool // the list is from just now, not from last time
	typed         string
	turn          int // counts searches, so a slow old one can't replace a newer one
	found         []foundFile
	total         int
	at            int
	note          string
	err           error
	width, height int
	quit          bool
	paint         ui.Painter
}

type (
	loadedList  struct{ list *fileList }
	scannedList struct {
		list *fileList
		err  error
	}
	foundFiles struct {
		turn, total int
		files       []foundFile
	}
	searchNews string
	searchTick struct{}
)

func (f finder) Init() tea.Cmd {
	return tea.Batch(func() tea.Msg {
		if f.saved == "" {
			return nil
		}
		list, err := loadFiles(f.saved)
		if err != nil {
			return nil // the scan makes a new one
		}
		return loadedList{list}
	}, func() tea.Msg {
		list, err := f.scan()
		return scannedList{list, err}
	}, nextSearchTick())
}

func nextSearchTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return searchTick{} })
}

func (f finder) look() tea.Cmd {
	list, typed, turn := f.list, f.typed, f.turn
	if list == nil || strings.TrimSpace(typed) == "" {
		return nil
	}
	return func() tea.Msg {
		ids, total := list.find(typed, searchRows)
		news := foundFiles{turn: turn, total: total}
		for _, id := range ids {
			file := foundFile{path: list.path(id), folder: list.flags[id]&isDir != 0}
			info, err := os.Lstat(file.path)
			if errors.Is(err, fs.ErrNotExist) { // it went away since
				news.total--
				continue
			}
			if err == nil {
				file.size, file.changed = info.Size(), info.ModTime()
			}
			news.files = append(news.files, file)
		}
		return news
	}
}

func (f finder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		f.width, f.height = msg.Width, msg.Height
	case searchTick:
		if !f.fresh && f.err == nil {
			return f, nextSearchTick() // draws the count again
		}
	case loadedList:
		if f.list == nil {
			f.list = msg.list
			return f, f.look()
		}
	case scannedList:
		if f.err = msg.err; msg.err == nil {
			f.list, f.fresh = msg.list, true
			return f, f.look()
		}
	case foundFiles:
		if msg.turn == f.turn {
			f.found, f.total = msg.files, msg.total
			f.at = max(0, min(f.at, len(f.found)-1))
		}
	case searchNews:
		f.note = string(msg)
	case tea.KeyMsg:
		return f.press(msg)
	}
	return f, nil
}

func (f finder) press(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f.note = ""
	before := f.typed
	page := max(1, f.height-6)
	last := max(0, len(f.found)-1)
	switch msg.String() {
	case "ctrl+c":
		f.quit = true
		return f, tea.Quit
	case "esc":
		if f.typed == "" {
			f.quit = true
			return f, tea.Quit
		}
		f.typed = ""
	case "up":
		f.at = max(0, f.at-1)
	case "down":
		f.at = min(last, f.at+1)
	case "pgup":
		f.at = max(0, f.at-page)
	case "pgdown":
		f.at = min(last, f.at+page)
	case "enter":
		return f, f.act(showInFolder, "Showed it in "+fileManager+".")
	case "ctrl+o":
		return f, f.act(openFile, "Opened it.")
	case "ctrl+y":
		return f, f.act(ui.Copy, "Copied where it is.")
	case "backspace":
		if f.typed != "" {
			_, size := utf8.DecodeLastRuneInString(f.typed)
			f.typed = f.typed[:len(f.typed)-size]
		}
	case "ctrl+u":
		f.typed = ""
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			f.typed += string(msg.Runes)
		}
	}
	if f.typed == before {
		return f, nil
	}
	f.at = 0
	f.turn++
	if strings.TrimSpace(f.typed) == "" {
		f.found, f.total = nil, 0
	}
	return f, f.look()
}

// act does something with the picked file.
func (f finder) act(do func(string) error, done string) tea.Cmd {
	if f.at >= len(f.found) {
		return nil
	}
	path := f.found[f.at].path
	return func() tea.Msg {
		if err := do(path); err != nil {
			return searchNews("That didn't work: " + err.Error())
		}
		return searchNews(done)
	}
}

func (f finder) View() string {
	const blue, gray = "#3B82F6", "#7C7C88"
	if f.quit {
		return ""
	}
	wide := max(20, f.width-1)
	status := ""
	switch {
	case f.err != nil:
		status = "Couldn't list the files: " + f.err.Error()
	case f.list == nil:
		status = "Listing every file for the first time: " + commas(int(f.seen.Load())) + " so far" + quickNote()
	case strings.TrimSpace(f.typed) == "":
		status = commas(len(f.list.parents)) + " files and folders"
	case f.total > len(f.found):
		status = fmt.Sprintf("The best %d of %s. Type more to narrow it down.", len(f.found), commas(f.total))
	default:
		status = commas(f.total) + " found"
	}
	if f.list != nil && !f.fresh && f.err == nil {
		status += ". Catching up on changes since last time"
	}
	lines := []string{f.paint.Text(blue, "Search: ") + cut(f.typed, wide-9) + "█", f.paint.Text(gray, cut(status, wide)), ""}

	room := max(1, f.height-5)
	top := min(max(0, f.at-room/2), max(0, len(f.found)-room))
	home, _ := os.UserHomeDir()
	for i := top; i < min(len(f.found), top+room); i++ {
		line := f.row(f.found[i], home, wide-2)
		if i == f.at {
			lines = append(lines, f.paint.Text(blue, "> "+line))
		} else {
			lines = append(lines, "  "+line)
		}
	}
	for len(lines) < room+3 {
		lines = append(lines, "")
	}
	keys := "Enter shows it in " + fileManager + "   Ctrl+O opens it   Ctrl+Y copies where it is   Esc clears"
	if f.typed == "" {
		keys = "Type part of a name   Esc leaves"
	}
	if f.note != "" {
		keys = f.note
	}
	if lines = append(lines, "", f.paint.Text(gray, cut(keys, wide))); len(lines) > f.height {
		lines = lines[:max(1, f.height)]
	}
	return strings.Join(lines, "\n")
}

// row fits a file on one line: name, folder, size and date.
func (f finder) row(file foundFile, home string, wide int) string {
	name, folder := printable(filepath.Base(file.path)), printable(shortPath(filepath.Dir(file.path), home))
	about := ""
	if wide >= 70 && !file.changed.IsZero() {
		size := "folder"
		if !file.folder {
			size = ui.Size(file.size)
		}
		about = fmt.Sprintf("  %9s  %s", size, file.changed.Format("2006-01-02"))
	}
	space := wide - utf8.RuneCountInString(about)
	first := min(max(utf8.RuneCountInString(name), space*2/5), space*3/5)
	name = cut(name, first)
	rest := space - first - 2
	if n := utf8.RuneCountInString(folder); n > rest && rest > 1 { // the end says the most
		folder = "…" + string([]rune(folder)[n-rest+1:])
	}
	return cut(fmt.Sprintf("%-*s  %-*s", first, name, max(0, rest), folder), space) + about
}

// printable keeps odd names from moving the cursor or changing colors.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7F || r >= 0x80 && r < 0xA0 {
			return '?'
		}
		return r
	}, text)
}
