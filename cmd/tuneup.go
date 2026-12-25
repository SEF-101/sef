package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	var client, file string
	var noOpen, dryRun bool

	tuneup := &cobra.Command{
		Use:   "tuneup",
		Short: "Check, clean and speed up this computer, step by step",
		Long: "Check health and security, offer to clear caches, move big old files to the\n" +
			trashName + ", turn off startup items and fix security problems, then save a SEF-branded\n" +
			"report of what changed.\n\n" +
			"It asks before every change. Press Enter to skip a step.",
		Example: "  sef tuneup --client \"Pat Lee\"",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(checkupChecks) == 0 {
				return fmt.Errorf("tuneup does not work on %s yet", runtime.GOOS)
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			in := bufio.NewReader(cmd.InOrStdin())

			fmt.Fprint(out, "1 of 5: Checkup. Looking for updates can take a minute.\n\n")
			groups := checkGroups(ctx, out)
			before, risks := groups[0].Rows, groups[1].Rows
			safer := risks

			// A step that fails shouldn't stop the others.
			var done []string
			var errs []error
			for i, step := range []struct {
				title string
				run   func(context.Context, *bufio.Reader, io.Writer, bool) (string, error)
			}{
				{"Caches", tuneCaches},
				{"Big old files", tuneFiles},
				{"Startup", tuneStartup},
				{"Security", func(ctx context.Context, in *bufio.Reader, out io.Writer, dryRun bool) (string, error) {
					fixed, after, err := fixSecurity(ctx, in, out, risks, dryRun, false)
					safer = after
					if len(fixed) == 0 {
						return "", err
					}
					return "Fixed security problems: " + strings.Join(fixed, ", "), err
				}},
			} {
				fmt.Fprintf(out, "\n%d of 5: %s\n\n", i+2, step.title)
				did, err := step.run(ctx, in, out, dryRun)
				if did != "" {
					done = append(done, did)
				}
				if err != nil {
					fmt.Fprintln(out, "Problem:", err)
					errs = append(errs, err)
				}
			}
			if dryRun {
				fmt.Fprintln(out, "\nDry run: nothing was changed and no report was saved.")
				return errors.Join(errs...)
			}

			after := before
			if len(done) > 0 {
				fmt.Fprint(out, "\nChecking again.\n\n")
				again := checkFor(ctx, checksNamed("Disk", "Personal files", "Startup"), func([]finding) {})
				after = updated(before, again)
			}
			report := newReport(client, time.Now(), []reportGroup{{"This computer", after}, {"Security", safer}})
			report.Title = "Computer tune-up"
			report.Done = done
			if len(done) == 0 {
				report.Done = []string{"Checked this computer. Nothing was changed."}
			} else {
				report.Changes = append(changes(before, after), changes(risks, updated(risks, safer))...)
			}
			for _, c := range report.Changes {
				fmt.Fprintf(out, "  %s\n    before  %s\n    after   %s\n", c.Name, c.Before, c.After)
			}
			path, err := saveReport(file, report)
			if err != nil {
				return errors.Join(append(errs, err)...)
			}
			fmt.Fprintf(out, "\nSaved %s\n", path)
			if !noOpen {
				errs = append(errs, openFile(path))
			}
			return errors.Join(errs...)
		},
	}
	tuneup.Flags().StringVarP(&client, "client", "c", "", "name to put on the report")
	tuneup.Flags().StringVarP(&file, "out", "o", "", "where to save the report (default: a dated file in this folder)")
	tuneup.Flags().BoolVar(&noOpen, "no-open", false, "save the report without opening it")
	tuneup.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what each step finds without asking or changing anything")
	rootCmd.AddCommand(tuneup)
}

// checkFor runs checks with their own time limit, so waiting for answers doesn't use it up.
func checkFor(ctx context.Context, checks []check, show func([]finding)) []finding {
	ctx, cancel := context.WithTimeout(ctx, checkupTimeout)
	defer cancel()
	return runChecks(ctx, checks, show)
}

func tuneCaches(_ context.Context, in *bufio.Reader, out io.Writer, dryRun bool) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	freed, err := runClean(in, out, cfg, dryRun, false)
	if freed == 0 {
		return "", err
	}
	return "Cleared " + ui.Size(freed) + " of caches that apps rebuild when they need them", err
}

func tuneFiles(ctx context.Context, in *bufio.Reader, out io.Writer, dryRun bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	fmt.Fprint(out, "Looking through personal files. This can take a few minutes on a slow or very full disk.\n\n")
	s, err := personalFiles(ctx, home, home)
	if err != nil {
		return "", err
	}
	old := oldFiles(s.files, time.Now().AddDate(-1, 0, 0))
	printOld(out, old, home, !dryRun)
	printUnreadable(out, s.unreadable)
	if dryRun {
		return "", nil
	}
	// File names stay out of the report: they can be private.
	moved, err := offerTrash(ctx, in, out, old[:min(spaceRows, len(old))], nil)
	if len(moved) == 0 {
		return "", err
	}
	return fmt.Sprintf("Moved %s (%s) to the %s. The space comes back once it's emptied",
		count(len(moved), "old file"), ui.Size(sumUp("", moved).size), trashName), err
}

func tuneStartup(ctx context.Context, in *bufio.Reader, out io.Writer, dryRun bool) (string, error) {
	listing, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	items, listErr := startupItems(listing)
	items = slices.DeleteFunc(items, func(i startupItem) bool { return !i.on })
	if len(items) == 0 {
		if listErr == nil {
			fmt.Fprintln(out, "Nothing opens at startup.")
		}
		return "", listErr
	}
	byName(items)
	width := nameWidth(items)
	for i, item := range items {
		fmt.Fprintf(out, "%4d. %-*s  %s\n", i+1, width, item.name, item.detail)
	}
	if dryRun {
		return "", listErr
	}

	var off []string
	errs := []error{listErr}
	for _, i := range pickNumbers(in, out, "\nTurn any off? Type their numbers, or press Enter for none:", len(items)) {
		flipping, cancel := context.WithTimeout(ctx, startupTimeout)
		_, err := flipStartup(flipping, items[i], false)
		cancel()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		off = append(off, items[i].name)
		fmt.Fprintf(out, "Turned off %s. To undo: sef startup on %s\n", items[i].name, quoted(items[i].id))
	}
	if len(off) == 0 {
		return "", errors.Join(errs...)
	}
	return "Stopped these from opening at startup: " + strings.Join(off, ", "), errors.Join(errs...)
}

// updated replaces the findings that were checked again.
func updated(before, again []finding) []finding {
	after := slices.Clone(before)
	for i, f := range after {
		for _, new := range again {
			if new.Name == f.Name && new.Status != unknown {
				after[i] = new
			}
		}
	}
	return after
}

func changes(before, after []finding) []change {
	var changed []change
	for i, f := range before {
		if f.Value != after[i].Value {
			changed = append(changed, change{f.Name, f.Value, after[i].Value})
		}
	}
	return changed
}
