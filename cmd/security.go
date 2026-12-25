package cmd

import (
	"bufio"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func init() {
	var all bool
	security := &cobra.Command{
		Use:    "security",
		Short:  "Check that this computer is protected. The same as sef checkup security",
		Args:   cobra.NoArgs,
		Hidden: true, // it still works for whoever is used to it
		RunE:   func(cmd *cobra.Command, args []string) error { return runSecurity(cmd, all, false) },
	}
	security.Flags().BoolVarP(&all, "all", "a", false, "also show everything that's fine")
	rootCmd.AddCommand(security)
}

// runSecurity is a checkup of only the protection.
func runSecurity(cmd *cobra.Command, all, ask bool) error {
	out := cmd.OutOrStdout()
	fmt.Fprint(out, "Checking this computer's protection.\n\n")
	r := &results{out: out, all: all, number: ask || canAsk(out)}
	found := r.run(cmd.Context(), securityChecks)
	fmt.Fprintf(out, "\n%s\n", r.conclusion(found))
	if !all {
		fmt.Fprintln(out, "To see everything: sef checkup security --all")
	}
	if r.number {
		offerFixes(cmd, bufio.NewReader(cmd.InOrStdin()), out, r.helpful)
	} else if slices.ContainsFunc(found, canHelp) {
		fmt.Fprintln(out, "To fix these one by one: sef secure")
	}
	return nil
}

// judgeMacVersion goes by Apple's habit of releasing one version every fall and
// fixing the newest three.
func judgeMacVersion(version string, now time.Time) finding {
	f := finding{Name: "System", Value: "macOS " + version}
	var major int
	if _, err := fmt.Sscanf(version, "%d", &major); err != nil {
		f.Status = unknown
		return f
	}
	if major < 26 {
		major += 10 // the numbers jumped from 15 to 26
	}
	newest := now.Year() - 2000
	if now.Month() >= time.October {
		newest++
	}
	if major < newest-2 {
		f.Value += ", which is too old for Apple's security fixes"
		f.Status, f.Advice = bad, "Install a newer macOS. If this Mac can't, plan on replacing it."
	}
	return f
}

// Windows 11 starts at this build. Windows 10 stopped getting free fixes in 2025.
const windows11 = 22000

func judgeWindowsVersion(name string, build int, server bool) finding {
	f := finding{Name: "System", Value: strings.TrimPrefix(name, "Microsoft ")}
	switch {
	case server:
		f.Status = info
	case build < windows11:
		f.Value += ", which no longer gets regular security fixes"
		f.Status, f.Advice = bad, "Upgrade to Windows 11. If this computer can't, plan on replacing it."
	}
	return f
}

// longLock is how long an unlocked screen may sit there.
const longLock = 15 * time.Minute

// judgeScreenLock takes how long after the screen turns off it asks for a password.
func judgeScreenLock(asks bool, after time.Duration, advice string) finding {
	f := finding{Name: "Screen lock", Value: "Asks for a password as soon as the screen turns off"}
	switch {
	case !asks:
		f.Value, f.Status, f.Advice = "Never asks for a password", warn, advice
	case after > 0:
		f.Value = "Asks for a password " + minutes(after) + " after the screen turns off"
		if after > longLock {
			f.Status, f.Advice = warn, advice
		}
	}
	return f
}

func minutes(d time.Duration) string {
	if d < time.Minute {
		return count(int(d.Seconds()), "second")
	}
	return count(int(d.Minutes()), "minute")
}

// remoteTools are programs that let someone else see or control a computer. Scammers
// ask people to install them, and helpers forget to remove them.
var remoteTools = []string{
	"AnyDesk", "Chrome Remote Desktop", "ConnectWise", "GoToAssist", "GoToMyPC", "LogMeIn", "Parsec", "RealVNC",
	"RemotePC", "RustDesk", "ScreenConnect", "Splashtop", "Supremo", "TeamViewer", "TightVNC", "UltraViewer",
	"UltraVNC", "Zoho Assist",
}

// remoteToolsIn picks the remote control programs out of a list of program names.
func remoteToolsIn(programs []string) []string {
	var found []string
	for _, tool := range remoteTools {
		if slices.ContainsFunc(programs, func(program string) bool {
			return strings.Contains(strings.ToLower(program), strings.ToLower(tool))
		}) {
			found = append(found, tool)
		}
	}
	return found
}

// judgeRemote takes the system's own ways in that are turned on, and the programs found.
func judgeRemote(on, tools []string, where string) []finding {
	f := finding{Name: "Remote access", Value: "Off"}
	if len(on) > 0 {
		f.Value, f.Status = strings.Join(on, " and ")+" turned on", warn
		f.Advice = "If nobody uses this to get in, turn it off in " + where + "."
	}
	found := []finding{f}
	if len(tools) > 0 {
		found = append(found, finding{Name: "Remote apps", Value: strings.Join(tools, ", ") + " installed", Status: warn,
			Advice: "These let someone else control the computer. Remove any that you don't recognize or no longer use."})
	}
	return found
}
