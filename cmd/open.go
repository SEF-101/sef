package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// place is a settings page or a tool that comes with the system. The names are the same
// everywhere, and each system says where they are in open_<os>.go.
type place struct {
	name, about string
	words       []string // other things people call it
}

var places = []place{
	{"settings", "Settings", []string{"system settings", "control panel", "preferences"}},
	{"wifi", "Wi-Fi", []string{"wi-fi", "wireless"}},
	{"network", "Network", []string{"internet", "ethernet", "dns", "ip"}},
	{"vpn", "VPN", nil},
	{"bluetooth", "Bluetooth", []string{"bt"}},
	{"sound", "Sound", []string{"audio", "volume", "speakers", "headphones"}},
	{"display", "Displays", []string{"displays", "screen", "monitor", "resolution"}},
	{"battery", "Battery and sleep", []string{"power", "sleep"}},
	{"keyboard", "Keyboard", []string{"typing"}},
	{"mouse", "Mouse", nil},
	{"trackpad", "Trackpad", []string{"touchpad"}},
	{"printers", "Printers and scanners", []string{"printer", "scanner"}},
	{"notifications", "Notifications", []string{"alerts"}},
	{"apps", "Installed apps", []string{"applications", "programs", "uninstall"}},
	{"defaults", "Which app opens what", []string{"default apps", "default browser"}},
	{"startup", "What opens at startup", []string{"login items"}},
	{"storage", "What fills the disk", []string{"space"}},
	{"updates", "System updates", []string{"update", "software update", "windows update"}},
	{"privacy", "Privacy", []string{"permissions"}},
	{"camera", "Which apps can use the camera", []string{"webcam"}},
	{"microphone", "Which apps can use the microphone", []string{"mic"}},
	{"security", "Virus protection and security", []string{"antivirus", "defender", "gatekeeper"}},
	{"firewall", "Firewall", nil},
	{"users", "People with an account here", []string{"accounts", "user"}},
	{"password", "Password and other ways to sign in", []string{"sign-in", "fingerprint", "touch id", "pin"}},
	{"remote", "Remote access and sharing", []string{"sharing", "remote desktop", "rdp", "remote login"}},
	{"date", "Date and time", []string{"time", "clock", "time zone"}},
	{"language", "Language and region", []string{"region"}},
	{"about", "About this computer", []string{"version", "computer name"}},
	{"tasks", "What's running", []string{"task manager", "activity monitor", "system monitor", "processes"}},
	{"disks", "Disks and partitions", []string{"disk utility", "disk management", "drives", "partitions"}},
	{"devices", "Hardware and drivers", []string{"device manager", "system information", "drivers", "hardware"}},
	{"logs", "System logs", []string{"event viewer", "console", "events"}},
	{"services", "Background services", nil},
	{"schedule", "Scheduled tasks", []string{"task scheduler"}},
	{"adapters", "Network adapters", []string{"network connections", "ncpa"}},
	{"registry", "Registry", []string{"regedit"}},
}

var errNoPlace = errors.New("no such settings page or tool")

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "open [name]",
		Short: "Open a settings page or system tool by name",
		Long: "Open a settings page or system tool without hunting for it. The names are the same on\n" +
			"Mac, Windows and Linux, and most other names for them work too. Run it alone for the list.",
		Example: "  sef open bluetooth\n  sef open devices\n  sef open task manager",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			here := placesHere()
			if len(args) > 0 {
				p, err := findPlace(here, strings.Join(args, " "))
				if err != nil {
					return err
				}
				return goTo(out, p)
			}
			if len(here) == 0 {
				return errors.New("found no settings app that sef knows. On Linux, those are GNOME's and KDE's")
			}
			for i, p := range here {
				fmt.Fprintf(out, "%4d. %-14s %s\n", i+1, p.name, p.about)
			}
			if !canAsk(out) {
				fmt.Fprintln(out, "\nTo open one: sef open wifi")
				return nil
			}
			p, ok := askPlace(bufio.NewReader(cmd.InOrStdin()), out, here)
			if !ok {
				return nil
			}
			return goTo(out, p)
		},
	})
}

// placesHere are the ones that this system has.
func placesHere() []place {
	return slices.DeleteFunc(slices.Clone(places), func(p place) bool { return !hasPlace(p.name) })
}

func goTo(out io.Writer, p place) error {
	if err := openPlace(p.name); err != nil {
		return fmt.Errorf("couldn't open %s: %w", p.name, err)
	}
	where := ""
	if overRemote() {
		where = ", on that computer's own screen"
	}
	fmt.Fprintf(out, "Opened %s%s.\n", p.name, where)
	return nil
}

func askPlace(in *bufio.Reader, out io.Writer, here []place) (place, bool) {
	for {
		fmt.Fprint(out, "\nOpen which? Type a name or number, or press Enter to leave: ")
		answer, err := in.ReadString('\n')
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return place{}, false
		}
		if n, bad := strconv.Atoi(answer); bad == nil && n >= 1 && n <= len(here) {
			return here[n-1], true
		}
		p, wrong := findPlace(here, answer)
		if wrong == nil {
			return p, true
		}
		fmt.Fprintln(out, wrong)
		if err != nil {
			return place{}, false
		}
	}
}

// findPlace takes a whole name first, then the start of one, as long as it's clear which.
// The names in the list come before other words for the same thing.
func findPlace(here []place, text string) (place, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	starts := func(name string) bool { return text != "" && strings.HasPrefix(name, text) }
	for _, matches := range []func(p place) bool{
		func(p place) bool { return p.name == text || slices.Contains(p.words, text) },
		func(p place) bool { return starts(p.name) },
		func(p place) bool { return slices.ContainsFunc(p.words, starts) },
	} {
		var found []place
		for _, p := range here {
			if matches(p) {
				found = append(found, p)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			var names []string
			for _, p := range found {
				names = append(names, p.name)
			}
			return place{}, fmt.Errorf("%q could be any of these: %s", text, strings.Join(names, ", "))
		}
	}
	for _, p := range places {
		if p.name == text || slices.Contains(p.words, text) {
			return place{}, fmt.Errorf("this system doesn't have a page for %s", p.name)
		}
	}
	return place{}, fmt.Errorf("%w: %s. See the list with: sef open", errNoPlace, text)
}
