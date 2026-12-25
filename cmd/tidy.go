package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// tidyFolders are where each kind of file goes. Kinds that aren't listed stay put.
var tidyFolders = []struct {
	name  string
	kinds []string
}{
	{"Pictures", slices.Concat(pictureTypes, []string{".svg", ".psd", ".raw", ".dng", ".cr2", ".nef", ".avif"})},
	{"Videos", slices.Concat(videoTypes, []string{".wmv", ".mpg", ".mpeg", ".srt"})},
	{"Sound", soundTypes},
	{"Documents", []string{".pdf", ".doc", ".docx", ".odt", ".rtf", ".txt", ".md", ".pages", ".xls", ".xlsx", ".ods", ".csv", ".numbers",
		".ppt", ".pptx", ".odp", ".key", ".epub"}},
	{"Installers", []string{".dmg", ".pkg", ".exe", ".msi", ".msix", ".appimage", ".deb", ".rpm", ".iso"}},
	{"Zip files", []string{".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".xz", ".bz2"}},
}

// tidyMove is one file, before and after. They are written down first, so that --undo
// works even after a crash.
type tidyMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type tidyRun struct {
	When  time.Time  `json:"when"`
	Dir   string     `json:"dir"`
	Moves []tidyMove `json:"moves"`
	Made  []string   `json:"made"` // folders that weren't there before
}

// mostTidies is how many can be undone.
const mostTidies = 20

func init() {
	var dryRun, yes, undo bool
	cmd := &cobra.Command{
		Use:   "tidy [folder]",
		Short: "Sort a messy Downloads folder or Desktop, with undo",
		Long: "Move loose files into folders by kind, such as Pictures, Documents and Installers.\n" +
			"Tidies Downloads unless you name another folder. Shows the plan and asks first.\n\n" +
			"Nothing is deleted or replaced. Folders, shortcuts, unfinished downloads and kinds it\n" +
			"doesn't know stay where they are. --undo puts the last batch back.",
		Example: "  sef tidy\n  sef tidy ~/Desktop\n  sef tidy --undo",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			journal, err := tidyPath()
			if err != nil {
				return err
			}
			if undo {
				if len(args) > 0 {
					return errors.New("--undo puts the last batch back, wherever it was, so don't name a folder")
				}
				return undoTidy(cmd.InOrStdin(), out, journal, dryRun, yes)
			}
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			dir := downloadsFolder(home)
			if len(args) == 1 {
				dir = args[0]
			}
			if dir, err = filepath.Abs(dir); err != nil {
				return err
			}
			if err := canTidy(cmd, home, dir); err != nil {
				return err
			}
			run, left, err := planTidy(dir)
			if err != nil {
				return err
			}
			if len(run.Moves) == 0 {
				fmt.Fprintln(out, "Nothing to tidy in", shortPath(dir, home)+".")
				return nil
			}
			printTidy(out, run, left, home)
			if dryRun {
				fmt.Fprintln(out, "Dry run: nothing was moved.")
				return nil
			}
			if !yes && !ui.Confirm(cmd.InOrStdin(), out, "Move them?") {
				fmt.Fprintln(out, "Nothing was moved.")
				return nil
			}
			return doTidy(out, journal, run)
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show the plan without moving anything")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "move without asking")
	cmd.Flags().BoolVar(&undo, "undo", false, "put back what the last tidy moved")
	rootCmd.AddCommand(cmd)
}

// tidyPath is next to the settings.
func tidyPath() (string, error) {
	settings, err := config.Path()
	return filepath.Join(filepath.Dir(settings), "tidy.json"), err
}

// downloadsFolder goes by its usual name, except where the language changes it.
func downloadsFolder(home string) string {
	usual := filepath.Join(home, "Downloads")
	if isFolder(usual) {
		return usual
	}
	for _, dir := range personalFolders() {
		if name := strings.ToLower(filepath.Base(dir)); strings.Contains(name, "download") || strings.Contains(name, "descarga") ||
			strings.Contains(name, "téléchargement") {
			return dir
		}
	}
	return usual
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// canTidy keeps to folders of loose files. Moving files in a project or an app breaks it.
func canTidy(cmd *cobra.Command, home, dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is a file, not a folder", dir)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if realHome, err := filepath.EvalSymlinks(home); err == nil {
		home = realHome
	}
	inside, err := filepath.Rel(home, real)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return errors.New("sef only tidies folders inside your home folder")
	}
	if inside == "." {
		return errors.New("that's your whole home folder. Name one inside it, such as Desktop")
	}
	if !newScanner(cmd.Context(), home).isYours(real) {
		return errors.New("files in there belong to apps, so sef won't move them")
	}
	for at := real; at != home; at = filepath.Dir(at) {
		entries, err := os.ReadDir(at)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if isProjectMark(e) || slices.Contains([]string{"package.json", "go.mod", "Cargo.toml", "Makefile", "pyproject.toml"}, e.Name()) {
				return fmt.Errorf("%s looks like a code project, so sef won't move its files", at)
			}
		}
	}
	return nil
}

func tidyFolder(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	for _, f := range tidyFolders {
		if ext != "" && slices.Contains(f.kinds, ext) {
			return f.name
		}
	}
	return ""
}

// planTidy decides where each file goes. Left is how many loose files stay.
func planTidy(dir string) (run tidyRun, left int, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return run, 0, err
	}
	run = tidyRun{When: time.Now(), Dir: dir}
	taken := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || isSystemFile(name) {
			continue
		}
		folder := tidyFolder(name)
		// A browser keeps an empty file under the real name while it downloads.
		unfinished := slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
			return e.Name() != name && slices.Contains([]string{name + ".crdownload", name + ".part", name + ".download", name + ".opdownload"}, e.Name())
		})
		if folder == "" || unfinished {
			left++
			continue
		}
		into := filepath.Join(dir, folder)
		if info, err := os.Lstat(into); errors.Is(err, fs.ErrNotExist) {
			if !slices.Contains(run.Made, into) {
				run.Made = append(run.Made, into)
			}
		} else if err != nil || !info.IsDir() { // a file or link has that name
			left++
			continue
		}
		run.Moves = append(run.Moves, tidyMove{filepath.Join(dir, name), freeName(filepath.Join(into, name), taken)})
	}
	return run, left, nil
}

// freeName adds a number when something already has the name.
func freeName(path string, taken map[string]bool) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for n := 1; ; n++ {
		if n > 1 {
			path = fmt.Sprintf("%s %d%s", base, n, ext)
		}
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) && !taken[strings.ToLower(path)] {
			taken[strings.ToLower(path)] = true
			return path
		}
	}
}

func printTidy(out io.Writer, run tidyRun, left int, home string) {
	fmt.Fprintln(out, "In", shortPath(run.Dir, home))
	for _, f := range tidyFolders {
		var names []string
		for _, m := range run.Moves {
			if filepath.Base(filepath.Dir(m.To)) == f.name {
				names = append(names, filepath.Base(m.From))
			}
		}
		if len(names) == 0 {
			continue
		}
		more := ""
		if len(names) > 3 {
			more = fmt.Sprintf(" and %d more", len(names)-3)
		}
		fmt.Fprintf(out, "  %-11s %-9s %s%s\n", f.name, count(len(names), "file"), strings.Join(names[:min(3, len(names))], ", "), more)
	}
	if left > 0 {
		fmt.Fprintf(out, "  %s will stay where %s.\n", count(left, "other file"), map[bool]string{true: "it is", false: "they are"}[left == 1])
	}
	fmt.Fprintln(out)
}

func doTidy(out io.Writer, journal string, run tidyRun) error {
	runs, err := readTidies(journal)
	if err != nil {
		return err
	}
	runs = append(runs, run)
	if err := writeTidies(journal, runs[max(0, len(runs)-mostTidies):]); err != nil {
		return fmt.Errorf("couldn't write down where files go, so nothing was moved: %w", err)
	}
	for _, dir := range run.Made {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
	}
	moved, errs := moveFiles(run.Moves)
	fmt.Fprintf(out, "Moved %s. To put them back: sef tidy --undo\n", count(moved, "file"))
	return errors.Join(errs...)
}

// moveFiles never replaces anything.
func moveFiles(moves []tidyMove) (moved int, errs []error) {
	for _, m := range moves {
		_, err := os.Lstat(m.To)
		if err == nil {
			err = errors.New("something with that name is already there")
		} else if errors.Is(err, fs.ErrNotExist) {
			err = os.Rename(m.From, m.To)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("couldn't move %s: %w", m.From, err))
			continue
		}
		moved++
	}
	return moved, errs
}

func undoTidy(in io.Reader, out io.Writer, journal string, dryRun, yes bool) error {
	runs, err := readTidies(journal)
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		fmt.Fprintln(out, "There's nothing to undo.")
		return nil
	}
	home, _ := os.UserHomeDir()
	last := runs[len(runs)-1]
	var back []tidyMove
	for _, m := range last.Moves {
		// Files that were moved or deleted since are left alone.
		if _, err := os.Lstat(m.To); err == nil {
			back = append(back, tidyMove{m.To, m.From})
		}
	}
	fmt.Fprintf(out, "This puts %s back in %s, from %s.\n", count(len(back), "file"), shortPath(last.Dir, home), last.When.Format("January 2 at 3:04 PM"))
	if gone := len(last.Moves) - len(back); gone > 0 {
		fmt.Fprintf(out, "%s moved or deleted since, so sef leaves %s.\n",
			count(gone, "file")+map[bool]string{true: " was", false: " were"}[gone == 1], map[bool]string{true: "it", false: "them"}[gone == 1])
	}
	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing was moved.")
		return nil
	}
	if !yes && !ui.Confirm(in, out, "Put them back?") {
		fmt.Fprintln(out, "Nothing was moved.")
		return nil
	}
	moved, errs := moveFiles(back)
	fmt.Fprintf(out, "Put back %s.\n", count(moved, "file"))
	if len(errs) > 0 {
		return errors.Join(errs...) // keep the record, to try again
	}
	for _, dir := range last.Made {
		os.Remove(dir) // only works when it is empty
	}
	return writeTidies(journal, runs[:len(runs)-1])
}

func readTidies(path string) ([]tidyRun, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var runs []tidyRun
	if err == nil {
		err = json.Unmarshal(data, &runs)
	}
	if err != nil {
		return nil, fmt.Errorf("couldn't read what was moved before: %w", err)
	}
	return runs, nil
}

func writeTidies(path string, runs []tidyRun) error {
	if len(runs) == 0 {
		return os.Remove(path)
	}
	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Swap a finished file in, so a crash can't leave half of one.
	if err := os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
