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
	"strconv"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// mostCheckups is how many the file keeps before the oldest go.
const mostCheckups = 50

// pastCheckup is one saved checkup. They stay on this computer.
type pastCheckup struct {
	When time.Time `json:"when"`
	By   string    `json:"by"` // the command that saved it
	Rows []finding `json:"rows"`
}

const dayFormat = "January 2, 2006"

func init() {
	var clear, yes bool

	history := &cobra.Command{
		Use:   "history [number]",
		Short: "Show past checkups and what changed since",
		Long: "List the checkups that checkup, report and tuneup saved on this computer, and compare\n" +
			"the newest with one from an earlier day. Give a number to see that one in full and\n" +
			"compare the newest with it.\n\n" +
			"They never leave this computer. The newest 50 are kept.",
		Example: "  sef history\n  sef history 3\n  sef history --clear",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			path, err := checkupsPath()
			if err != nil {
				return err
			}
			past, err := readCheckups(path)
			if err != nil {
				return err
			}
			if len(past) == 0 {
				fmt.Fprintln(out, "No checkups saved yet. Run one with: sef checkup")
				return nil
			}
			newest := past[len(past)-1]
			if clear {
				if !yes && !ui.Confirm(cmd.InOrStdin(), out, "Delete "+count(len(past), "saved checkup")+"?") {
					fmt.Fprintln(out, "Nothing was deleted.")
					return nil
				}
				if err := os.Remove(path); err != nil {
					return err
				}
				fmt.Fprintln(out, "Deleted", count(len(past), "saved checkup")+".")
				return nil
			}
			if len(args) == 1 {
				// Numbered from the newest, the way the list shows them.
				n, err := strconv.Atoi(args[0])
				if err != nil || n < 1 || n > len(past) {
					return fmt.Errorf("%q isn't a number from 1 to %d. See them with: sef history", args[0], len(past))
				}
				picked := past[len(past)-n]
				fmt.Fprintf(out, "%s, saved by sef %s\n\n", picked.When.Format(dayFormat+" at 3:04 PM"), picked.By)
				for _, f := range picked.Rows {
					f.Advice, f.Run = "", ""
					printFindings(out, []finding{f})
				}
				if n > 1 {
					printSince(out, picked, newest)
				}
				return nil
			}
			for i := range past {
				p := past[len(past)-1-i]
				fmt.Fprintf(out, "%4d. %-18s  %-8s  %s\n", i+1, p.When.Format(dayFormat), p.By, summary(p.Rows))
			}
			if before := lastVisit(past, newest.When); before != nil {
				printSince(out, *before, newest)
			} else {
				fmt.Fprintln(out, "\nAfter a checkup on another day, this also shows what changed.")
			}
			return nil
		},
	}
	history.Flags().BoolVar(&clear, "clear", false, "delete the saved checkups")
	history.Flags().BoolVarP(&yes, "yes", "y", false, "delete without asking")
	rootCmd.AddCommand(history)
}

func checkupsPath() (string, error) {
	settings, err := config.Path()
	return filepath.Join(filepath.Dir(settings), "checkups.json"), err
}

func readCheckups(path string) ([]pastCheckup, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var past []pastCheckup
	if err := json.Unmarshal(data, &past); err != nil {
		return nil, fmt.Errorf("%s is damaged. To start over, delete it: %w", path, err)
	}
	return past, nil
}

// remember saves a checkup and returns the last one from an earlier day, if any.
func remember(by string, rows []finding, now time.Time) (*pastCheckup, error) {
	path, err := checkupsPath()
	if err != nil {
		return nil, err
	}
	past, err := readCheckups(path)
	if err != nil {
		return nil, err
	}
	before := lastVisit(past, now)
	rows = slices.DeleteFunc(slices.Clone(rows), func(f finding) bool { return f.Private })
	past = append(past, pastCheckup{When: now, By: by, Rows: rows})
	data, err := json.Marshal(past[max(0, len(past)-mostCheckups):])
	if err != nil {
		return before, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return before, err
	}
	// Written next to it first, so running out of space can't damage the old ones.
	if err := os.WriteFile(path+".new", data, 0o600); err != nil {
		return before, err
	}
	return before, os.Rename(path+".new", path)
}

// rememberQuietly is for commands whose real work is done: not being able to save the
// checkup is worth a mention, not a failure.
func rememberQuietly(out io.Writer, by string, rows []finding) *pastCheckup {
	before, err := remember(by, rows, time.Now())
	if err != nil {
		fmt.Fprintln(out, "Couldn't save this for sef history:", err)
	}
	return before
}

// lastVisit is the newest checkup from a day before now. Several in one day are one
// visit, and what changed during it isn't news.
func lastVisit(past []pastCheckup, now time.Time) *pastCheckup {
	today := now.Local().Format(time.DateOnly)
	for i := len(past) - 1; i >= 0; i-- {
		if past[i].When.Local().Format(time.DateOnly) < today {
			return &past[i]
		}
	}
	return nil
}

func printSince(out io.Writer, before, after pastCheckup) {
	fmt.Fprintf(out, "\nFrom %s to %s\n\n", before.When.Format(dayFormat), after.When.Format(dayFormat))
	changed := sinceThen(before.Rows, after.Rows)
	if len(changed) == 0 {
		fmt.Fprintln(out, "  Nothing worth mentioning changed.")
	}
	printChanges(out, changed)
}

func printChanges(out io.Writer, changed []change) {
	for _, c := range changed {
		fmt.Fprintf(out, "  %s\n    before  %s\n    after   %s\n", c.Name, c.Before, c.After)
	}
}

// worthTracking are facts whose value matters even while nothing is wrong with them.
// Others, such as the busiest apps, are different every time.
var worthTracking = []string{"Computer", "Disk", "Battery", "Startup", "System"}

// sinceThen lists what got better, worse or otherwise different between two checkups.
// They can come from different commands, so it only compares what both looked at.
func sinceThen(before, after []finding) []change {
	problem := func(f finding) bool { return f.Status == warn || f.Status == bad }
	var changed []change
	for _, now := range after {
		i := slices.IndexFunc(before, func(f finding) bool { return f.Name == now.Name })
		if i < 0 || before[i].Status == unknown || now.Status == unknown || before[i].Value == now.Value {
			continue
		}
		if problem(before[i]) != problem(now) || before[i].Status == bad != (now.Status == bad) ||
			slices.Contains(worthTracking, now.Name) {
			changed = append(changed, change{now.Name, before[i].Value, now.Value})
		}
	}
	return changed
}

// allRows joins the groups of a page into one list.
func allRows(groups []reportGroup) []finding {
	var rows []finding
	for _, g := range groups {
		for _, f := range g.Rows {
			if !f.Private {
				rows = append(rows, f)
			}
		}
	}
	return rows
}

// sinceTitle heads the part of a report that compares it with an earlier visit.
func sinceTitle(before pastCheckup) string {
	return "Since " + strings.TrimSpace(before.When.Format(dayFormat))
}
