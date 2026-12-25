package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	var page, noOpen bool
	var client, file string

	move := &cobra.Command{
		Use:   "move",
		Short: "List what to bring to a new computer",
		Long: "Run this on the old computer. It lists the apps to install on the new one, with a command\n" +
			"that installs most of them at once, the folders to copy with their sizes, and what people\n" +
			"tend to forget. It only looks: nothing is copied or changed.\n\n" +
			"Use --page or --client to save the list as a SEF-branded page to work from.",
		Example: "  sef move\n  sef move --client \"Pat Lee\"",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
				return fmt.Errorf("move does not work on %s yet", runtime.GOOS)
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			var groups []reportGroup
			show := func(title string, rows []finding) {
				if len(rows) == 0 {
					return
				}
				groups = append(groups, reportGroup{title, rows})
				fmt.Fprintf(out, "%s\n\n", title)
				printFindings(out, rows)
				fmt.Fprintln(out)
			}

			fmt.Fprint(out, "Looking at the apps on this computer.\n\n")
			apps, err := moveApps(ctx)
			if err != nil {
				// The rest of the list is still useful.
				apps = []finding{{Name: "Apps", Value: "Couldn't list them: " + err.Error(), Status: unknown}}
			}
			show("Apps to install", apps)

			fmt.Fprint(out, "Adding up folders. This can take a few minutes on a slow or very full disk.\n\n")
			folders, err := moveFolders(ctx)
			if err != nil {
				return err
			}
			show("Folders to copy", folders)
			show("Easy to forget", forgotten())

			if !page && client == "" && file == "" {
				return nil
			}
			data := newReport(client, time.Now(), groups)
			data.Title, data.Summary = "Moving to a new computer", ""
			path, err := saveReport(file, data)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Saved %s\n", path)
			if noOpen {
				return nil
			}
			return openFile(path)
		},
	}
	move.Flags().BoolVarP(&page, "page", "p", false, "save the list as a page")
	move.Flags().StringVarP(&client, "client", "c", "", "name to put on the page")
	move.Flags().StringVarP(&file, "out", "o", "", "where to save the page (default: a dated file in this folder)")
	move.Flags().BoolVar(&noOpen, "no-open", false, "save the page without opening it")
	rootCmd.AddCommand(move)
}

func moveApps(ctx context.Context) ([]finding, error) {
	has, hasErr := installedApps(ctx, setupApps)
	var known []setupApp
	for _, app := range setupApps {
		if has[app.id] {
			known = append(known, app)
		}
	}
	others, err := otherApps(known)
	if len(known) == 0 && len(others) == 0 {
		return nil, errors.Join(hasErr, err)
	}
	rows := moveRows(known, others)
	if hasErr != nil {
		rows = append(rows, finding{Name: "Missing", Value: "Some apps couldn't be checked: " + hasErr.Error(), Status: unknown})
	}
	return rows, nil
}

func moveRows(known []setupApp, others []string) []finding {
	var rows []finding
	if len(known) > 0 {
		rows = append(rows, finding{Name: "All at once", Status: info,
			Value: "On the new computer, install sef and run: sef setup " + strings.Join(appIDs(known), " ")})
	}
	if len(others) > 0 {
		rows = append(rows, finding{Name: "By hand", Status: info, Value: strings.Join(others, ", ")})
	}
	return rows
}

// isKnownApp says whether a name on this computer is one that sef setup installs. Windows
// adds versions and makers to names, as in "Mozilla Firefox (x64 en-US)".
func isKnownApp(name string, known []setupApp) bool {
	words := " " + strings.ToLower(name) + " "
	return slices.ContainsFunc(known, func(app setupApp) bool {
		return strings.EqualFold(app.bundle, name) || strings.Contains(words, " "+strings.ToLower(app.name)+" ")
	})
}

// smallestMove keeps odd little folders off the list.
const smallestMove = 50_000_000

func moveFolders(ctx context.Context) ([]finding, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dirs := personalFolders()
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		dir := filepath.Join(home, entry.Name())
		if entry.IsDir() && isMovable(entry.Name()) && !slices.ContainsFunc(dirs, func(d string) bool { return within(d, dir) }) {
			dirs = append(dirs, dir)
		}
	}
	// One scanner for all, so files with two names are counted once.
	s := newScanner(ctx, home)
	var folders []spaceItem
	var rows []finding
	for i, dir := range dirs {
		inside, err := s.look(dir, false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			rows = append(rows, finding{Name: filepath.Base(dir), Value: "Couldn't look inside. Check it by hand", Status: unknown})
			continue
		}
		folder := sumUp(dir, inside)
		// Windows keeps a tiny settings file in folders that are otherwise empty.
		if folder.size > 4096 && (i < len(personalFolders()) || folder.size >= smallestMove) {
			folders = append(folders, folder)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	bySize(folders)
	var total int64
	var listed []finding
	for _, f := range folders {
		total += f.size
		name := filepath.Base(f.path)
		if len([]rune(name)) > 15 {
			listed = append(listed, finding{Name: ui.Size(f.size), Value: f.path, Status: info})
			continue
		}
		listed = append(listed, finding{Name: name, Value: ui.Size(f.size), Status: info})
	}
	if len(folders) > 0 {
		all := finding{Name: "Altogether", Value: ui.Size(total), Status: info}
		all.Advice = "Files that are only online, in iCloud or OneDrive, aren't counted and come back by signing in."
		listed = append(listed, all)
	}
	return append(listed, rows...), nil
}

// isMovable leaves out folders that belong to the system or its apps.
func isMovable(name string) bool {
	return !strings.HasPrefix(name, ".") && !slices.Contains([]string{"Library", "AppData", "Applications", "Public",
		"Contacts", "Favorites", "Links", "Saved Games", "Searches", "3D Objects"}, name)
}

func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

func forgotten() []finding {
	rows := []finding{
		{Name: "Passwords", Value: "Check that saved passwords show up in the browser or password manager on the new computer"},
		{Name: "Sign-in codes", Value: "Move the authenticator app if it's on this computer, or you can get locked out"},
		{Name: "Bookmarks", Value: "Turn on sync in the browser, or export them to a file"},
		{Name: "Licenses", Value: "Write down license keys, and sign out of apps that only allow a few computers, such as Adobe"},
		{Name: "Email", Value: "Look for mail or contacts kept only on this computer, such as in Outlook data files"},
		{Name: "Printers", Value: "Note the model of each printer and scanner, to add them again"},
		{Name: "Wi-Fi", Value: "Know the Wi-Fi password before you start"},
		{Name: "Before it goes", Value: "Keep the old computer for a week or two. Then get it ready with: sef wipe"},
	}
	for i := range rows {
		rows[i].Status = info
	}
	return rows
}
