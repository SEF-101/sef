package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// junk is a folder that can be deleted and will be rebuilt when needed.
type junk struct {
	label string
	path  string
	size  int64
}

func init() {
	var dryRun, yes bool

	clean := &cobra.Command{
		Use:   "clean",
		Short: "Clear caches and old node_modules to free up space",
		Long: "Clear caches from npm, Xcode, Homebrew, pip and picture previews, plus node_modules in projects you have not\n" +
			"touched lately. Shows what it found and asks before deleting anything.\n\n" +
			"Run sef config to find the settings file, then list your project folders in it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if len(cfg.ProjectDirs) == 0 {
				fmt.Fprint(cmd.OutOrStdout(), "No project folders set, so node_modules won't be checked. Add them with: sef config\n\n")
			}
			_, err = runClean(cmd.InOrStdin(), cmd.OutOrStdout(), cfg, dryRun, yes)
			return err
		},
	}
	clean.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would go without deleting it")
	clean.Flags().BoolVarP(&yes, "yes", "y", false, "delete without asking")
	rootCmd.AddCommand(clean)
}

// runClean shows what can be cleared, asks, and returns how much space it freed.
func runClean(in io.Reader, out io.Writer, cfg config.Config, dryRun, yes bool) (freed int64, err error) {
	found, err := findCaches()
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().AddDate(0, 0, -cfg.StaleDays)
	for _, dir := range cfg.ProjectDirs {
		stale, err := findStaleModules(dir, cutoff)
		if err != nil {
			fmt.Fprintf(out, "Skipping %s: %v\n", dir, err)
		}
		found = append(found, stale...)
	}
	if len(found) == 0 {
		fmt.Fprintln(out, "Nothing to clean.")
		return 0, nil
	}

	var total int64
	for _, j := range found {
		fmt.Fprintf(out, "%10s  %-20s %s\n", ui.Size(j.size), j.label, j.path)
		total += j.size
	}
	fmt.Fprintf(out, "%10s  total\n\n", ui.Size(total))

	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing was deleted.")
		return 0, nil
	}
	if !yes && !ui.Confirm(in, out, "Permanently delete these?") {
		fmt.Fprintln(out, "Nothing was deleted.")
		return 0, nil
	}

	var errs []error
	for _, j := range found {
		if err := os.RemoveAll(j.path); err != nil {
			errs = append(errs, err)
			continue
		}
		freed += j.size
	}
	fmt.Fprintf(out, "Freed %s.\n", ui.Size(freed))
	return freed, errors.Join(errs...)
}

// findCaches returns the known cache folders that exist and are not empty.
func findCaches() ([]junk, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var candidates []junk
	switch runtime.GOOS {
	case "darwin":
		candidates = []junk{
			{label: "Xcode builds", path: filepath.Join(home, "Library/Developer/Xcode/DerivedData")},
			{label: "Homebrew downloads", path: filepath.Join(home, "Library/Caches/Homebrew")},
			{label: "npm cache", path: filepath.Join(home, ".npm/_cacache")},
		}
	case "linux":
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		candidates = []junk{
			{label: "thumbnails", path: filepath.Join(cache, "thumbnails")},
			{label: "pip downloads", path: filepath.Join(cache, "pip")},
			{label: "npm cache", path: filepath.Join(home, ".npm/_cacache")},
		}
	case "windows":
		if local := os.Getenv("LocalAppData"); local != "" {
			candidates = []junk{{label: "npm cache", path: filepath.Join(local, "npm-cache", "_cacache")}}
		}
	}

	var found []junk
	for _, j := range candidates {
		// Lstat: a cache that is a link points somewhere the user chose, so leave it.
		info, err := os.Lstat(j.path)
		if err != nil || !info.IsDir() {
			continue
		}
		if j.size = folderSize(j.path); j.size > 0 {
			found = append(found, j)
		}
	}
	return found, nil
}

// findStaleModules finds node_modules in projects with no file changed since cutoff.
func findStaleModules(root string, cutoff time.Time) ([]junk, error) {
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	var found []junk
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			// Unreadable folders are skipped, not fatal.
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		switch entry.Name() {
		case ".git":
			return fs.SkipDir
		case "node_modules":
			project := filepath.Dir(path)
			// Without a package.json there is no way to reinstall it.
			if _, err := os.Stat(filepath.Join(project, "package.json")); err == nil && untouchedSince(project, cutoff) {
				found = append(found, junk{"node_modules", path, folderSize(path)})
			}
			return fs.SkipDir
		}
		return nil
	})
	return found, err
}

// untouchedSince reports whether every file in a project, ignoring node_modules
// and .git, is older than cutoff. Anything unreadable counts as touched.
func untouchedSince(project string, cutoff time.Time) bool {
	err := filepath.WalkDir(project, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "node_modules" || entry.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Name() == ".DS_Store" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) {
			return errors.New("recently changed")
		}
		return nil
	})
	return err == nil
}

func folderSize(root string) int64 {
	var total int64
	filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
