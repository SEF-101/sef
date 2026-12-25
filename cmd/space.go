package cmd

import (
	"bufio"
	"cmp"
	"context"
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

// rootLevels is how many levels of items a scan keeps: those in the folder, and
// those one step further in.
const rootLevels = 2

// scanSlots is how many folders to read at once. Most of the time goes to waiting
// for the disk, so it is well above the number of processor cores.
const scanSlots = 64

func init() {
	var old, copies, trash bool

	space := &cobra.Command{
		Use:   "space [folder]",
		Short: "Show what is filling the disk, biggest first",
		Long: "Show the biggest folders and files in your home folder, plus installed apps, and\n" +
			"what grew since an earlier scan. Name a folder to look inside that one instead.\n\n" +
			"Nothing is deleted. With --trash you can pick files to move to the " + trashName + ".\n" +
			"Files kept online by iCloud or OneDrive don't count, because they take no space\n" +
			"here. On a Mac, your terminal may ask for permission to look in some folders. Any\n" +
			"you refuse are left out.",
		Example: "  sef space\n  sef space --old --trash\n  sef space ~/Downloads --duplicates",
		Args:    cobra.MaximumNArgs(1),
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

			var s *scanner
			var files []spaceItem // the ones that can go to the Trash
			var groups [][]spaceItem
			if old || copies {
				fmt.Fprint(out, "Looking through your files. This can take a few minutes on a slow or very full disk.\n\n")
				if s, err = personalFiles(cmd.Context(), home, root); err != nil {
					return err
				}
				if old {
					files = oldFiles(s.files, time.Now().AddDate(-1, 0, 0))
					printOld(out, files, home, trash)
					files = files[:min(spaceRows, len(files))]
				} else {
					if groups, err = duplicates(cmd.Context(), s.files); err != nil {
						return err
					}
					printDuplicates(out, groups, home, trash)
					groups = groups[:min(spaceRows, len(groups))]
					files = slices.Concat(groups...)
				}
				printUnreadable(out, s.unreadable)
			} else {
				if s, err = showSpace(cmd.Context(), out, home, root, len(args) == 0, trash); err != nil {
					return err
				}
				files = s.biggest
			}
			if !trash {
				return nil
			}
			_, err = offerTrash(cmd.Context(), bufio.NewReader(cmd.InOrStdin()), out, files, groups)
			return err
		},
	}
	space.Flags().BoolVar(&old, "old", false, "list big files not changed in over a year")
	space.Flags().BoolVar(&copies, "duplicates", false, "list big files that have identical copies")
	space.Flags().BoolVar(&trash, "trash", false, "pick files from the list to move to the "+trashName)
	space.MarkFlagsMutuallyExclusive("old", "duplicates")
	rootCmd.AddCommand(space)
}

// showSpace prints the biggest folders and files in root, plus installed apps and
// what grew when looking at the whole computer.
func showSpace(ctx context.Context, out io.Writer, home, root string, whole, numbered bool) (*scanner, error) {
	if whole {
		for _, f := range runChecks(ctx, checksNamed("Disk"), func([]finding) {}) {
			fmt.Fprintf(out, "%s.\n", f.Value)
		}
	}
	fmt.Fprint(out, "Adding up sizes. This can take a few minutes on a slow or very full disk.\n\n")

	s := newScanner(ctx, home)
	items, err := s.look(root, s.isYours(root))
	if err != nil {
		return nil, err
	}
	if whole {
		for _, dir := range systemFolders() {
			// Missing ones are fine: not every computer has them all.
			if inside, err := s.look(dir, false); err == nil {
				items = append(items, sumUp(dir, inside))
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	printSpace(out, items, s.biggest, home, numbered)
	if whole {
		path, err := historyPath()
		if err == nil {
			err = compareSpace(out, path, items, s.unreadable, home, time.Now())
		}
		if err != nil {
			fmt.Fprintf(out, "\nCouldn't save this scan to compare with next time: %v\n", err)
		}
	}
	printUnreadable(out, s.unreadable)
	return s, nil
}

func printUnreadable(out io.Writer, folders int) {
	if folders == 0 {
		return
	}
	fmt.Fprintf(out, "\nCouldn't look in %s, so there may be more.\n", count(folders, "folder"))
	if runtime.GOOS == "darwin" {
		fmt.Fprintln(out, "To include more, turn on your terminal app in System Settings > Privacy & Security > Full Disk Access.")
	}
}

// spaceItem is a file or folder and the disk space it takes.
type spaceItem struct {
	path    string
	size    int64 // on the disk
	length  int64 // of a file's contents, which can differ from size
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
	ctx   context.Context
	home  string
	slots chan struct{}
	links sync.Map // files with several names, so each counts once
	// filesOnly collects every personal file and skips folders that apps manage.
	filesOnly bool

	mu         sync.Mutex
	biggest    []spaceItem
	files      []spaceItem // only with filesOnly
	unreadable int
}

func newScanner(ctx context.Context, home string) *scanner {
	return &scanner{ctx: ctx, home: home, slots: make(chan struct{}, scanSlots)}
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
	return s.folder(root, info, personal, rootLevels).inside, nil
}

// folder adds up one folder, keeping the items inside it for the given number of levels.
func (s *scanner) folder(path string, root fs.FileInfo, personal bool, levels int) spaceItem {
	if s.ctx.Err() != nil {
		return spaceItem{}
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrPermission) {
		s.mu.Lock()
		s.unreadable++
		s.mu.Unlock()
	}
	// Inside root, code projects are left alone too: their files depend on each other.
	if s.filesOnly && levels < rootLevels && slices.ContainsFunc(entries, isProjectMark) {
		return spaceItem{}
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
			personal := personal && s.isPersonal(child)
			if !onSameDisk(child, info, root) || s.filesOnly && !personal {
				continue
			}
			add := func() {
				inside[i] = s.folder(child, root, personal, levels-1)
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
			inside[i] = spaceItem{path: child, size: size, length: info.Size(), changed: lastChanged(info)}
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
	if s.filesOnly && file.size > 0 && file.length >= smallestFile {
		s.files = append(s.files, file)
	}
	if file.size == 0 || len(s.biggest) == spaceRows && file.size <= s.biggest[spaceRows-1].size {
		return
	}
	s.biggest = append(s.biggest, file)
	bySize(s.biggest)
	s.biggest = s.biggest[:min(spaceRows, len(s.biggest))]
}

func isProjectMark(entry fs.DirEntry) bool {
	return entry.Name() == ".git" || filepath.Ext(entry.Name()) == ".xcodeproj"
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
	if filepath.Dir(dir) == s.home && (name == "Library" || name == "AppData" || name == "snap") {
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

func printSpace(out io.Writer, items, files []spaceItem, home string, numbered bool) {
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
		printFiles(out, files, home, numbered)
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
