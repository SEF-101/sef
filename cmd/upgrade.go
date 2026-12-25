package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// upgrade is an app with a newer version waiting.
type upgrade struct {
	name string   // what people call it
	ids  []string // what the installer calls it. Shared parts are one upgrade with many
	kind string   // cask or formula, on a Mac
	from string
	to   string
}

func init() {
	var dryRun, yes bool

	cmd := &cobra.Command{
		Use:   "upgrade [app]...",
		Short: "Update your apps all at once",
		Long: "List the apps with a newer version and update the ones you pick, one after the other.\n" +
			"Save your work first: updating an app can close it.\n\n" + upgradeCovers + "\n\n" +
			"To update sef itself, use: sef update",
		Example: "  sef upgrade\n  sef upgrade zoom vlc\n  sef upgrade --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
				return fmt.Errorf("upgrade does not work on %s yet", runtime.GOOS)
			}
			out := cmd.OutOrStdout()
			fmt.Fprint(out, "Looking for newer versions. This can take a minute.\n\n")
			waiting, err := findUpgrades(cmd.Context())
			if err != nil {
				return err
			}
			picked, err := namedUpgrades(waiting, args)
			if err != nil {
				return err
			}
			if len(picked) == 0 {
				fmt.Fprintln(out, "Everything is up to date.")
				return nil
			}
			width := 0
			for _, u := range picked {
				width = max(width, len([]rune(u.name)))
			}
			for i, u := range picked {
				line := fmt.Sprintf("%4d. %-*s  %s", i+1, width, u.name, u.from)
				if u.to != "" {
					line += " → " + u.to
				}
				fmt.Fprintln(out, line)
			}
			if dryRun {
				fmt.Fprintln(out, "\nDry run: nothing was updated.")
				return nil
			}
			if !yes {
				picked = pickUpgrades(bufio.NewReader(cmd.InOrStdin()), out, picked)
			}
			if len(picked) == 0 {
				fmt.Fprintln(out, "Nothing was updated.")
				return nil
			}
			fmt.Fprintln(out)
			return runUpgrades(cmd.Context(), out, picked, installUpgrade)
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "list what would be updated without updating it")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "update without asking")
	rootCmd.AddCommand(cmd)
}

// namedUpgrades keeps the ones that were asked for, or all of them.
func namedUpgrades(waiting []upgrade, names []string) ([]upgrade, error) {
	if len(names) == 0 {
		return waiting, nil
	}
	var picked []upgrade
	for _, name := range names {
		// The names from sef setup work here too.
		wanted := []string{name}
		if app, err := lookUpApps([]string{name}); err == nil {
			wanted = append(wanted, packageName(app[0]))
		}
		i := slices.IndexFunc(waiting, func(u upgrade) bool {
			return slices.ContainsFunc(wanted, func(name string) bool {
				if name == "" {
					return false
				}
				id := u.ids[0]
				return strings.EqualFold(u.name, name) || strings.EqualFold(id, name) ||
					strings.EqualFold(id[strings.LastIndex(id, ".")+1:], name)
			})
		})
		if i < 0 {
			return nil, fmt.Errorf("there's no update waiting for %q. See them all with: sef upgrade --dry-run", name)
		}
		if !slices.ContainsFunc(picked, func(u upgrade) bool { return u.name == waiting[i].name }) {
			picked = append(picked, waiting[i])
		}
	}
	return picked, nil
}

func pickUpgrades(in *bufio.Reader, out io.Writer, waiting []upgrade) []upgrade {
	for {
		fmt.Fprint(out, "\nUpdate which? Type all, their numbers, or press Enter for none: ")
		answer, err := in.ReadString('\n')
		if strings.EqualFold(strings.TrimSpace(answer), "all") {
			return waiting
		}
		numbers, bad := parseNumbers(answer, len(waiting))
		if bad == "" {
			var picked []upgrade
			for _, n := range numbers {
				picked = append(picked, waiting[n])
			}
			return picked
		}
		if err != nil {
			fmt.Fprintln(out)
			return nil
		}
		fmt.Fprintf(out, "%q isn't a number from 1 to %d.\n", bad, len(waiting))
	}
}

// runUpgrades updates apps one by one. One that fails doesn't stop the rest.
func runUpgrades(ctx context.Context, out io.Writer, picked []upgrade, install func(context.Context, upgrade) error) error {
	var failed []string
	for i, u := range picked {
		fmt.Fprintf(out, "[%d/%d] Updating %s\n", i+1, len(picked), u.name)
		if err := install(ctx, u); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(out, "  ✗ %v\n", err)
			failed = append(failed, u.name)
			continue
		}
		fmt.Fprintln(out, "  ✓ Done")
	}
	fmt.Fprintf(out, "\nUpdated %d of %d.\n", len(picked)-len(failed), len(picked))
	if len(failed) > 0 {
		return errors.New("couldn't update " + strings.Join(failed, ", "))
	}
	return nil
}

// catalogName is what sef setup calls a package, or its own name.
func catalogName(id string) string {
	for _, app := range setupApps {
		if strings.EqualFold(packageName(app), id) {
			return app.name
		}
	}
	return id
}
