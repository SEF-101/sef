package cmd

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"slices"
	"time"

	"github.com/spf13/cobra"
)

// crash is one time that something stopped working.
type crash struct {
	app  string
	when time.Time
	// froze means it stopped answering, rather than quitting by itself.
	froze bool
	// whole means the entire computer went down.
	whole bool
	// system means it came with the computer, mostly parts that work unseen.
	system bool
}

func init() {
	var days int

	crashes := &cobra.Command{
		Use:   "crashes",
		Short: "Show which apps crashed or froze lately",
		Long: "Read the crash records that the system keeps, and list which apps crashed or froze, how\n" +
			"often, and when it last happened. It only looks: nothing is changed or sent anywhere.\n\n" +
			"Systems throw away old records, so going back further than a month may not show more.",
		Example: "  sef crashes\n  sef crashes --days 7",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
				return fmt.Errorf("crashes does not work on %s yet", runtime.GOOS)
			}
			if days < 1 {
				return fmt.Errorf("--days must be at least 1")
			}
			out := cmd.OutOrStdout()
			now := time.Now()
			found, err := findCrashes(cmd.Context(), now.AddDate(0, 0, -days))
			if err != nil {
				return err
			}
			if len(found) == 0 {
				fmt.Fprintf(out, "Nothing crashed or froze in the last %s.\n", count(days, "day"))
				return nil
			}
			apps := addUpCrashes(found)
			width := 0
			for _, a := range apps {
				width = max(width, len([]rune(a.name)))
			}
			show := func(title string, system bool) {
				shown := 0
				for _, a := range apps {
					if a.system != system {
						continue
					}
					if shown++; shown == 1 {
						fmt.Fprintf(out, "%s, last %s:\n\n", title, count(days, "day"))
					}
					fmt.Fprintf(out, "  %-*s  %s, last %s\n", width, a.name, a.often(), daysAgo(a.last, now))
				}
				if shown > 0 {
					fmt.Fprintln(out)
				}
			}
			show("Crashed or froze", false)
			show("Came with the system", true)
			if apps[0].whole {
				fmt.Fprintln(out, "The whole computer going down can mean failing parts, heat or a bad driver. If it keeps\nhappening, back up and get it looked at.")
			}
			if slices.ContainsFunc(apps, func(a crashedApp) bool { return !a.whole && !a.system && a.total() >= oftenCrashed }) {
				fmt.Fprintln(out, "For an app that keeps crashing, update it first with: sef upgrade\nIf that doesn't help, remove it and install it again.")
			} else if slices.ContainsFunc(apps, func(a crashedApp) bool { return !a.whole && !a.system }) {
				fmt.Fprintln(out, "An app crashing once or twice is normal.")
			}
			if slices.ContainsFunc(apps, func(a crashedApp) bool { return a.system }) {
				fmt.Fprintln(out, "System parts restart by themselves. If you notice problems, install the system's updates.")
			}
			return nil
		},
	}
	crashes.Flags().IntVar(&days, "days", 30, "how far back to look")
	rootCmd.AddCommand(crashes)
}

// oftenCrashed is when crashing stops being bad luck.
const oftenCrashed = 3

// crashedApp adds up what happened to one app.
type crashedApp struct {
	name           string
	crashed, froze int
	last           time.Time
	whole, system  bool
}

func (a crashedApp) total() int { return a.crashed + a.froze }

func (a crashedApp) often() string {
	times := func(n int) string {
		if n == 1 {
			return "once"
		}
		return fmt.Sprintf("%d times", n)
	}
	switch {
	case a.whole:
		return "went down " + times(a.crashed)
	case a.froze == 0:
		return "crashed " + times(a.crashed)
	case a.crashed == 0:
		return "froze " + times(a.froze)
	}
	return "crashed " + times(a.crashed) + " and froze " + times(a.froze)
}

// addUpCrashes groups crashes by app: the whole computer first, then the most often.
func addUpCrashes(found []crash) []crashedApp {
	var apps []crashedApp
	for _, c := range found {
		i := slices.IndexFunc(apps, func(a crashedApp) bool { return a.name == c.app && a.whole == c.whole })
		if i < 0 {
			i = len(apps)
			apps = append(apps, crashedApp{name: c.app, whole: c.whole, system: c.system})
		}
		if c.froze {
			apps[i].froze++
		} else {
			apps[i].crashed++
		}
		if c.when.After(apps[i].last) {
			apps[i].last = c.when
		}
	}
	slices.SortStableFunc(apps, func(a, b crashedApp) int {
		if a.whole != b.whole {
			if a.whole {
				return -1
			}
			return 1
		}
		return cmp.Or(b.total()-a.total(), b.last.Compare(a.last))
	})
	return apps
}

func daysAgo(when, now time.Time) string {
	midnight := func(t time.Time) time.Time {
		y, m, d := t.Local().Date()
		return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
	}
	switch days := int(midnight(now).Sub(midnight(when)).Hours() / 24); days {
	case 0:
		return "today"
	case 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
}

// crashDays is how far back a checkup looks, so fixed problems drop off soon.
const crashDays = 14

func checkCrashes(ctx context.Context) ([]finding, error) {
	found, err := findCrashes(ctx, time.Now().AddDate(0, 0, -crashDays))
	if err != nil {
		return nil, err
	}
	return []finding{judgeCrashes(addUpCrashes(found))}, nil
}

func judgeCrashes(apps []crashedApp) finding {
	apps = slices.DeleteFunc(slices.Clone(apps), func(a crashedApp) bool { return a.system })
	f := finding{Name: "Crashes", Value: "No app crashed often lately"}
	if len(apps) == 0 || !apps[0].whole && apps[0].total() < oftenCrashed {
		return f
	}
	f.Value = fmt.Sprintf("%s %s in %d days", apps[0].name, apps[0].often(), crashDays)
	f.Status, f.Run = warn, "sef crashes"
	f.Advice = "Update that app, or remove it and install it again."
	if apps[0].whole {
		f.Advice = "If this keeps happening, back up and have the computer looked at."
	}
	return f
}
