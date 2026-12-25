package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// spaceRows is how many folders and files to list.
const spaceRows = 10

// scanSlots is how many folders to read at once. Most of the time goes to waiting
// for the disk, so it is well above the number of processor cores.
const scanSlots = 64

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "space [folder]",
		Short: "Show what is filling the disk, biggest first",
		Long: "Show the biggest folders and files in your home folder, plus installed apps.\n" +
			"Name a folder to look inside that one instead.\n\n" +
			"It only looks: nothing is deleted. Files kept online by iCloud or OneDrive don't\n" +
			"count, because they take no space here. On a Mac, your terminal may ask for\n" +
			"permission to look in some folders. Any you refuse are left out.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			root := home
			if len(args) == 1 {
				if root, err = filepath.Abs(args[0]); err != nil {
					return err
				}
			}
			if info, err := os.Stat(root); err != nil {
				return err
			} else if !info.IsDir() {
				return fmt.Errorf("%s is a file, not a folder", root)
			}

			if len(args) == 0 {
				for _, c := range checkupChecks {
					if c.name != "Disk" {
						continue
					}
					if found, err := c.run(cmd.Context()); err == nil && len(found) > 0 {
						fmt.Fprintf(out, "%s.\n", found[0].Value)
					}
				}
			}
			fmt.Fprint(out, "Adding up sizes. This can take a few minutes on a slow or very full disk.\n\n")

			s := newScanner(home)
			items, err := s.look(root, s.isYours(root))
			if err != nil {
				return err
			}
			if len(args) == 0 {
				for _, dir := range systemFolders() {
					// Missing ones are fine: not every computer has them all.
					if inside, err := s.look(dir, false); err == nil {
						items = append(items, sumUp(dir, inside))
					}
				}
			}
			printSpace(out, items, s.biggest, home)
			if s.unreadable > 0 {
				fmt.Fprintf(out, "\nCouldn't look in %s, so the real total is higher.\n", count(s.unreadable, "folder"))
				if runtime.GOOS == "darwin" {
					fmt.Fprintln(out, "To include more, turn on your terminal app in System Settings > Privacy & Security > Full Disk Access.")
				}
			}
			return nil
		},
	})
}

// spaceItem is a file or folder and the disk space it takes.
type spaceItem struct {
	path    string
	size    int64
	folder  bool
	changed time.Time   // files only
	inside  []spaceItem // only filled in for the folders that are listed
}

func sumUp(path string, inside []spaceItem) spaceItem {
	item := spaceItem{path: path, folder: true, inside: inside}
	for _, i := range inside {
		item.size += i.size
	}
	return item
}

// scanner adds up folders, several at a time.
type scanner struct {
	home  string
	slots chan struct{}
	links sync.Map // files with several names, so each counts once

	mu         sync.Mutex
	biggest    []spaceItem
	unreadable int
}

func newScanner(home string) *scanner {
	return &scanner{home: home, slots: make(chan struct{}, scanSlots)}
}

// look lists what is directly in root with sizes. Files count as personal, and so
// can be named as the biggest, only when personal is set.
func (s *scanner) look(root string, personal bool) ([]spaceItem, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.ReadDir(root); err != nil {
		return nil, err
	}
	return s.folder(root, info, personal, 2).inside, nil
}

// folder adds up one folder, keeping the items inside it for the given number of levels.
func (s *scanner) folder(path string, root fs.FileInfo, personal bool, levels int) spaceItem {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrPermission) {
		s.mu.Lock()
		s.unreadable++
		s.mu.Unlock()
	}
	inside := make([]spaceItem, len(entries))
	var wait sync.WaitGroup
	for i, entry := range entries {
		child := filepath.Join(path, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue // deleted since it was listed
		}
		switch {
		case info.IsDir():
			if !onSameDisk(child, info, root) {
				continue
			}
			add := func() {
				inside[i] = s.folder(child, root, personal && s.isPersonal(child), levels-1)
			}
			select {
			case s.slots <- struct{}{}:
				wait.Go(func() {
					defer func() { <-s.slots }()
					add()
				})
			default: // everyone is busy, so do it here
				add()
			}
		case info.Mode().IsRegular():
			size, link := sizeOnDisk(child, info)
			if link != nil {
				if _, counted := s.links.LoadOrStore(link, true); counted {
					continue
				}
			}
			inside[i] = spaceItem{path: child, size: size, changed: info.ModTime()}
			if personal && !isSystemFile(entry.Name()) {
				s.noteFile(inside[i])
			}
		}
	}
	wait.Wait()
	item := sumUp(path, inside)
	if levels <= 0 {
		item.inside = nil
	}
	return item
}

// noteFile keeps the biggest files seen so far, biggest first.
func (s *scanner) noteFile(file spaceItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if file.size == 0 || len(s.biggest) == spaceRows && file.size <= s.biggest[spaceRows-1].size {
		return
	}
	s.biggest = append(s.biggest, file)
	bySize(s.biggest)
	s.biggest = s.biggest[:min(spaceRows, len(s.biggest))]
}

// isSystemFile spots hidden files and the ones Windows keeps an account's settings in.
func isSystemFile(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(strings.ToLower(name), "ntuser.")
}

// isPersonal is false for folders that apps manage. Deleting single files in those
// breaks things, so they are never named as big files.
func (s *scanner) isPersonal(dir string) bool {
	name := filepath.Base(dir)
	if strings.HasPrefix(name, ".") || name == "node_modules" || name == "Pods" {
		return false
	}
	if filepath.Dir(dir) == s.home && (name == "Library" || name == "AppData") {
		return false
	}
	// These look like single files on a Mac but are folders.
	switch strings.ToLower(filepath.Ext(name)) {
	case ".app", ".bundle", ".framework", ".xcframework", ".photoslibrary", ".musiclibrary", ".tvlibrary",
		".imovielibrary", ".fcpbundle", ".logicx", ".band", ".sparsebundle", ".xcarchive":
		return false
	}
	return true
}

// isYours reports whether a folder and everything above it is personal.
func (s *scanner) isYours(dir string) bool {
	for dir != s.home && dir != filepath.Dir(dir) {
		if !s.isPersonal(dir) || slices.Contains(systemFolders(), dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
	return true
}

func bySize(items []spaceItem) {
	slices.SortFunc(items, func(a, b spaceItem) int {
		return cmp.Or(cmp.Compare(b.size, a.size), strings.Compare(a.path, b.path))
	})
}

func printSpace(out io.Writer, items, files []spaceItem, home string) {
	total := sumUp("", items).size
	items = slices.DeleteFunc(items, func(i spaceItem) bool { return i.size == 0 })
	if len(items) == 0 {
		fmt.Fprintln(out, "Nothing here takes up space.")
		return
	}
	bySize(items)
	fmt.Fprintln(out, "Taking the most space")
	var shown int64
	top := items[:min(spaceRows, len(items))]
	// Don't spend lines on things too small to matter.
	for len(top) > 1 && top[len(top)-1].size < total/1000 {
		top = top[:len(top)-1]
	}
	for _, item := range top {
		fmt.Fprintf(out, "%10s  %s%s\n", ui.Size(item.size), shortPath(item.path, home), mostly(item))
		shown += item.size
	}
	if rest := len(items) - len(top); rest > 0 {
		fmt.Fprintf(out, "%10s  %s\n", ui.Size(total-shown), count(rest, "smaller item"))
	}
	fmt.Fprintf(out, "%10s  total\n", ui.Size(total))

	if len(files) > 0 {
		fmt.Fprintln(out, "\nBiggest files of yours")
		for _, f := range files {
			fmt.Fprintf(out, "%10s  %s, changed %s\n", ui.Size(f.size), shortPath(f.path, home), f.changed.Format("Jan 2006"))
		}
	}
	if slices.ContainsFunc(top, func(i spaceItem) bool { return i.folder }) {
		fmt.Fprintln(out, "\nTo look inside a folder, add it: sef space <folder>")
	}
}

// mostly names the two biggest things in a folder when it's worth knowing.
func mostly(item spaceItem) string {
	if filepath.Ext(item.path) == ".app" {
		return "" // it's one thing to the person using it
	}
	bySize(item.inside)
	var parts []string
	for _, i := range item.inside[:min(2, len(item.inside))] {
		if i.size >= item.size/10 && i.size > 0 {
			parts = append(parts, filepath.Base(i.path)+" "+ui.Size(i.size))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// shortPath writes the home folder as ~, except on Windows where not every
// terminal understands it.
func shortPath(path, home string) string {
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok && runtime.GOOS != "windows" {
		return "~/" + rest
	}
	return path
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
