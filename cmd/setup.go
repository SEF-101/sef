package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	var list, dryRun, yes, bundles bool
	var use, save, forget string

	setup := &cobra.Command{
		Use:   "setup [app]...",
		Short: "Pick apps from a checklist and install them all at once",
		Long: "Show a checklist of popular apps, then install everything you tick, one after the\n" +
			"other. Apps this computer already has are skipped. Name apps to go without the\n" +
			"checklist.\n\n" +
			"Apps come from Homebrew on a Mac and winget on Windows, which download them from\n" +
			"their makers. On Linux they come from Flathub, where some are packaged by volunteers\n" +
			"instead of the maker, and from apt. Installing accepts each app's own license terms.\n\n" +
			"A bundle is a list of apps saved under a name. Use --save to make one, from the\n" +
			"checklist or from names, and --bundle to install it.",
		Example: "  sef setup\n  sef setup chrome zoom 1password\n  sef setup --list\n" +
			"  sef setup --save office chrome zoom slack\n  sef setup --bundle office",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			apps := availableApps()
			if len(apps) == 0 {
				return fmt.Errorf("setup does not work on %s yet", runtime.GOOS)
			}
			if list {
				printApps(out, apps)
				return nil
			}
			switch {
			case bundles:
				return printBundles(out)
			case forget != "":
				return forgetBundle(out, forget)
			case save != "":
				return saveBundle(cmd.Context(), out, apps, save, args)
			}
			picked, err := findApps(args)
			if err != nil {
				return err
			}
			if use != "" {
				bundled, err := bundleApps(out, use)
				if err != nil {
					return err
				}
				for _, app := range bundled {
					if !slices.Contains(picked, app) {
						picked = append(picked, app)
					}
				}
				if len(picked) == 0 {
					return fmt.Errorf("nothing in %s is available for this kind of computer", use)
				}
			}
			fmt.Fprintln(out, "Looking at which apps are already here.")
			has, err := installedApps(cmd.Context(), apps)
			if err != nil {
				return err
			}
			if len(args) == 0 && use == "" {
				if picked, err = pickApps(cmd.Context(), apps, has, "install"); err != nil {
					return err
				}
			}

			var todo []setupApp
			for _, app := range picked {
				if has[app.id] {
					fmt.Fprintf(out, "  ✓ %s is already installed\n", app.name)
				} else {
					todo = append(todo, app)
				}
			}
			if len(todo) == 0 {
				fmt.Fprintln(out, "Nothing to install.")
				return nil
			}
			fmt.Fprintf(out, "\nThis installs %s: %s.\nIt also accepts each app's license terms.\n\n", count(len(todo), "app"), appNames(todo))
			if dryRun {
				fmt.Fprintln(out, "Dry run: nothing was installed.")
				return nil
			}
			if !yes && !ui.Confirm(cmd.InOrStdin(), out, "Install?") {
				fmt.Fprintln(out, "Nothing was installed.")
				return nil
			}
			if err := prepareInstaller(cmd.Context(), cmd.InOrStdin(), out, yes); err != nil {
				return err
			}
			return installApps(cmd.Context(), out, todo, picked, installApp)
		},
	}
	setup.Flags().BoolVarP(&list, "list", "l", false, "list the apps and the names to use")
	setup.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be installed without installing it")
	setup.Flags().BoolVarP(&yes, "yes", "y", false, "install without asking")
	setup.Flags().StringVarP(&use, "bundle", "b", "", "install the apps in a bundle")
	setup.Flags().StringVar(&save, "save", "", "save apps as a bundle with this name, without installing them")
	setup.Flags().StringVar(&forget, "forget", "", "delete a bundle. Its apps stay installed")
	setup.Flags().BoolVar(&bundles, "bundles", false, "list your bundles")
	setup.MarkFlagsMutuallyExclusive("list", "bundles", "bundle", "save", "forget")
	rootCmd.AddCommand(setup)
}

func availableApps() []setupApp {
	return slices.DeleteFunc(slices.Clone(setupApps), func(app setupApp) bool { return packageName(app) == "" })
}

// findApps looks up apps for this computer by what the person typed.
func findApps(names []string) ([]setupApp, error) {
	found, err := lookUpApps(names)
	if err != nil {
		return nil, err
	}
	for _, app := range found {
		if packageName(app) == "" {
			return nil, errors.New(app.name + " isn't available for this kind of computer. See the names with: sef setup --list")
		}
	}
	return found, nil
}

// lookUpApps finds apps by name, for any kind of computer.
func lookUpApps(names []string) ([]setupApp, error) {
	var found []setupApp
	var wrong []string
	for _, name := range names {
		i := slices.IndexFunc(setupApps, func(app setupApp) bool {
			return strings.EqualFold(app.id, name) || strings.EqualFold(app.name, name)
		})
		if i < 0 {
			wrong = append(wrong, fmt.Sprintf("there's no app called %q on the list", name))
		} else if !slices.Contains(found, setupApps[i]) {
			found = append(found, setupApps[i])
		}
	}
	if len(wrong) > 0 {
		return nil, errors.New(strings.Join(wrong, ", and ") + ". See the names with: sef setup --list")
	}
	return found, nil
}

func printApps(out io.Writer, apps []setupApp) {
	group := ""
	for _, app := range apps {
		if app.group != group {
			if group != "" {
				fmt.Fprintln(out)
			}
			group = app.group
			fmt.Fprintln(out, group)
		}
		fmt.Fprintf(out, "  %-16s %s\n", app.id, app.name)
	}
	fmt.Fprintln(out, "\nTo install some: sef setup chrome zoom")
}

func appNames(apps []setupApp) string {
	var names []string
	for _, app := range apps {
		names = append(names, app.name)
	}
	return strings.Join(names, ", ")
}

// installApps installs apps one by one. One that fails doesn't stop the rest.
func installApps(ctx context.Context, out io.Writer, todo, picked []setupApp, install func(context.Context, setupApp) error) error {
	var failed []string
	for i, app := range todo {
		fmt.Fprintf(out, "[%d/%d] Installing %s\n", i+1, len(todo), app.name)
		if err := install(ctx, app); err != nil {
			fmt.Fprintf(out, "  ✗ %v\n", err)
			failed = append(failed, app.name)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		fmt.Fprintln(out, "  ✓ Done")
	}
	fmt.Fprintf(out, "\nInstalled %d of %d.\n", len(todo)-len(failed), len(todo))
	printElsewhere(out, picked)
	if len(failed) > 0 {
		return fmt.Errorf("couldn't install %s", strings.Join(failed, ", "))
	}
	return nil
}

// lastLines picks the end of a program's output, where the reason for a failure is.
func lastLines(text string, most int) string {
	var lines []string
	// winget draws its progress over one line with carriage returns.
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line != "" && !strings.ContainsAny(line, "█▒") && len(line) > 1 {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines[max(0, len(lines)-most):], "\n    ")
}
