package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// removable is an app that sef can remove. Each system fills in what it needs to.
type removable struct {
	name string
	kind string // what removes it, such as cask or flatpak
	id   string // what that calls it
	path string // where the app is, when it's one file or folder
	from string // more to search by, such as the maker
}

func init() {
	var dryRun, yes, data bool

	cmd := &cobra.Command{
		Use:   "remove [app]...",
		Short: "Uninstall apps, and the files they leave behind",
		Long: "List the installed apps and uninstall the ones you pick. Then list the settings and\n" +
			"saved data they left behind, and ask whether to move those to the " + trashName + ".\n\n" + removeCovers + "\n\n" +
			"To remove sef itself, use: sef uninstall",
		Example: "  sef remove\n  sef remove zoom\n  sef remove zoom --data",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, in := cmd.OutOrStdout(), bufio.NewReader(cmd.InOrStdin())
			fmt.Fprint(out, "Looking at which apps are here.\n\n")
			apps, err := findRemovable(cmd.Context())
			if err != nil {
				return err
			}
			slices.SortFunc(apps, func(a, b removable) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
			picked, unsure, err := namedApps(apps, args)
			if err != nil {
				return err
			}
			if len(unsure) > 0 {
				for i, app := range unsure {
					fmt.Fprintf(out, "%4d. %s\n", i+1, app.name)
				}
				if len(args) == 0 && dryRun {
					return nil
				}
				if yes {
					return errors.New("several apps match. Say exactly which one")
				}
				for _, i := range pickNumbers(in, out, "\nRemove which? Type their numbers, or press Enter for none:", len(unsure)) {
					picked = append(picked, unsure[i])
				}
			}
			if len(picked) == 0 {
				fmt.Fprintln(out, "Nothing was removed.")
				return nil
			}

			// Look now, because some of the clues go away with the app.
			left := make([][]string, len(picked))
			fmt.Fprintln(out, "This uninstalls:")
			for i, app := range picked {
				left[i] = appLeftovers(cmd.Context(), app)
				fmt.Fprintln(out, " ", strings.TrimSpace(app.name+"  "+app.path))
			}
			fmt.Fprintln(out)
			if dryRun {
				printLeftovers(out, slices.Concat(left...))
				fmt.Fprintln(out, "Dry run: nothing was removed.")
				return nil
			}
			if !yes && !ui.Confirm(in, out, "Uninstall?") {
				fmt.Fprintln(out, "Nothing was removed.")
				return nil
			}
			var gone, failed, files []string
			for i, app := range picked {
				fmt.Fprintf(out, "Removing %s\n", app.name)
				if err := removeApp(cmd.Context(), app); err != nil {
					fmt.Fprintf(out, "  ✗ %v\n", err)
					failed = append(failed, app.name)
					continue
				}
				fmt.Fprintln(out, "  ✓ Done")
				gone, files = append(gone, app.name), append(files, left[i]...)
			}
			err = nil
			if len(failed) > 0 {
				err = errors.New("couldn't remove " + strings.Join(failed, ", "))
			}
			return errors.Join(err, offerLeftovers(cmd.Context(), in, out, files, yes, data))
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would go without removing it")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "uninstall without asking, but leave settings and saved data")
	cmd.Flags().BoolVar(&data, "data", false, "also move settings and saved data to the "+trashName+" without asking")
	rootCmd.AddCommand(cmd)
}

// namedApps finds the apps that were asked for. Unsure are the ones to pick from, when a
// name fits several or none was given.
func namedApps(apps []removable, names []string) (picked, unsure []removable, err error) {
	if len(names) == 0 {
		return nil, apps, nil
	}
	add := func(list []removable, more ...removable) []removable {
		for _, app := range more {
			if !slices.Contains(list, app) {
				list = append(list, app)
			}
		}
		return list
	}
	for _, name := range names {
		// The names from sef setup work here too.
		wanted := []string{strings.ToLower(name)}
		if app, err := lookUpApps([]string{name}); err == nil {
			for _, other := range []string{packageName(app[0]), app[0].name, app[0].bundle} {
				if other != "" {
					wanted = append(wanted, strings.ToLower(other))
				}
			}
		}
		var exact, partly []removable
		for _, app := range apps {
			title := strings.ToLower(app.name)
			if slices.Contains(wanted, title) || slices.Contains(wanted, strings.ToLower(app.id)) {
				exact = append(exact, app)
			} else if strings.Contains(title, wanted[0]) || strings.Contains(strings.ToLower(app.from), wanted[0]) {
				partly = append(partly, app)
			}
		}
		if len(exact) == 0 {
			exact = partly
		}
		switch len(exact) {
		case 0:
			return nil, nil, fmt.Errorf("there's no app called %q that sef can remove. See them all with: sef remove", name)
		case 1:
			picked = add(picked, exact[0])
		default:
			unsure = add(unsure, exact...)
		}
	}
	return picked, unsure, nil
}

func printLeftovers(out io.Writer, files []string) {
	if len(files) == 0 {
		return
	}
	home, _ := os.UserHomeDir()
	fmt.Fprintln(out, "Settings and saved data")
	var total int64
	for _, path := range files {
		size := folderSize(path)
		total += size
		fmt.Fprintf(out, "%10s  %s\n", ui.Size(size), shortPath(path, home))
	}
	fmt.Fprintf(out, "%s in all.\n\n", ui.Size(total))
}

func offerLeftovers(ctx context.Context, in io.Reader, out io.Writer, files []string, yes, data bool) error {
	// The uninstaller may have taken some along.
	files = slices.DeleteFunc(files, func(path string) bool { _, err := os.Lstat(path); return err != nil })
	if len(files) == 0 {
		return nil
	}
	fmt.Fprintln(out)
	printLeftovers(out, files)
	if !data {
		if yes {
			fmt.Fprintln(out, "Left those in place. Add --data to move them to the "+trashName+" too.")
			return nil
		}
		fmt.Fprintln(out, "These can hold things you want, such as saved games, messages or notes.")
		if !ui.Confirm(in, out, "Move them to the "+trashName+"?") {
			fmt.Fprintln(out, "Left them in place.")
			return nil
		}
	}
	var errs []error
	for _, path := range files {
		if err := moveToTrash(ctx, path); err != nil {
			errs = append(errs, fmt.Errorf("couldn't move %s: %w", path, err))
		}
	}
	fmt.Fprintf(out, "Moved %d of %d to the %s.\n", len(files)-len(errs), len(files), trashName)
	return errors.Join(errs...)
}
