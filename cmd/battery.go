package cmd

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "battery",
		Short: "Show the battery's health and what is using it up",
		Long: "Show how worn the battery is, how much is left, what is using the most energy right now\n" +
			"and, on a Mac, what keeps it from sleeping. It only looks: nothing is changed.",
		Args:   cobra.NoArgs,
		Hidden: true, // part of sef checkup now, and still works on its own
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(batteryChecks) == 0 {
				return fmt.Errorf("battery does not work on %s yet", runtime.GOOS)
			}
			out := cmd.OutOrStdout()
			health, err := checkBattery(cmd.Context())
			if err != nil {
				return err
			}
			if len(health) == 0 {
				fmt.Fprintln(out, "This computer doesn't have a battery.")
				return nil
			}
			printFindings(out, health)
			found := append(health, checkFor(cmd.Context(), batteryChecks, func(f []finding) { printFindings(out, f) })...)
			if !slices.ContainsFunc(found, func(f finding) bool { return f.Status == warn || f.Status == bad }) {
				fmt.Fprintln(out, "\nTo make it last longer: quit apps that use a lot, and turn the screen's brightness down.")
			}
			return nil
		},
	})
}

// judgeCharge describes how full it is now. left is how long until it's empty, or full
// when it's charging, and 0 when the computer doesn't know.
func judgeCharge(percent int, plugged, charging bool, left time.Duration) finding {
	f := finding{Name: "Charge", Value: fmt.Sprintf("%d%%", percent), Status: info}
	about := ""
	if left > 0 {
		about = ", about " + hoursMinutes(left)
	}
	switch {
	case charging:
		f.Value += ", charging"
		if about != "" {
			f.Value += about + " until full"
		}
	case plugged && percent >= 95:
		f.Value += ", plugged in and full"
	case plugged:
		f.Value += ", plugged in but not charging"
		f.Advice = "That can be on purpose, to make the battery last longer. If it never charges, try another charger."
	default:
		f.Value += ", on battery"
		if about != "" {
			f.Value += about + " left"
		}
	}
	return f
}

func hoursMinutes(d time.Duration) string {
	minutes := int(d.Minutes())
	if minutes < 60 {
		return count(minutes, "minute")
	}
	text := count(minutes/60, "hour")
	if minutes%60 > 0 {
		text += " " + count(minutes%60, "minute")
	}
	return text
}

// judgeEnergy names the apps with the biggest share of the energy that apps use. The
// cpu field holds that energy, in whatever measure the system has.
func judgeEnergy(running []process) finding {
	total := 0.0
	byName := map[string]float64{}
	for _, p := range running {
		byName[p.name] += p.cpu
		total += p.cpu
	}
	f := finding{Name: "Using the most", Value: "Nothing much", Status: info}
	if total <= 0 {
		return f
	}
	var names []string
	for name, used := range byName {
		if used/total >= 0.03 {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if byName[a] != byName[b] {
			return int(math.Copysign(1, byName[b]-byName[a]))
		}
		return strings.Compare(a, b)
	})
	var parts []string
	for _, name := range names[:min(5, len(names))] {
		parts = append(parts, fmt.Sprintf("%s %.0f%%", name, byName[name]/total*100))
	}
	if len(parts) > 0 {
		f.Value = strings.Join(parts, ", ")
	}
	return f
}
