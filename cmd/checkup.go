package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// Checking for updates is the slow part and can take half a minute.
const checkupTimeout = 90 * time.Second

// checkupOptions are the ways to run a checkup.
type checkupOptions struct {
	all, ask              bool
	save, withNet, noOpen bool
	client, file          string
	by                    string // the command it was asked for with
}

func init() {
	o := checkupOptions{by: "checkup"}
	checkup := &cobra.Command{
		Use:   "checkup [battery | crashes | security]",
		Short: "Check health, security, battery and crashes, and fix problems",
		Long: "Check disk space, memory, battery, security, updates, crashes, what opens at startup,\n" +
			"and which apps are using the most. It shows what needs attention, and you can type a\n" +
			"problem's number to fix it. Nothing is changed without that. Name one part to look\n" +
			"closer at only that.\n\n" +
			"--save also makes a SEF-branded web page that can be emailed or printed. IP addresses\n" +
			"are left out, but it lists the apps using the most and any security problems, so only\n" +
			"send it to the person it's about.\n\n" +
			"The result is kept on this computer for sef history. Security looks at settings, and\n" +
			"doesn't scan for viruses. On a Mac, your terminal may ask for permission to look in your\n" +
			"folders and to control System Events, which keeps the list of login items.",
		Example:   "  sef checkup\n  sef checkup --all\n  sef checkup battery\n  sef checkup --save --client \"Pat Lee\"",
		ValidArgs: []string{"battery", "crashes", "security"},
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			// These say something is wanted as a page.
			o.save = o.save || o.client != "" || o.file != "" || o.withNet || o.noOpen
			if len(args) == 0 {
				return runCheckup(cmd, o)
			}
			if o.save {
				return errors.New("a page is always about everything. Leave out " + args[0])
			}
			if args[0] == "security" {
				return runSecurity(cmd, o.all, o.ask)
			}
			return runCommand(cmd, cmd.InOrStdin(), args[0])
		},
	}
	checkup.Flags().BoolVarP(&o.all, "all", "a", false, "also show everything that's fine")
	checkup.Flags().BoolVarP(&o.save, "save", "s", false, "save it as a page to give a client")
	pageFlags(checkup, &o)
	// For the tests, which don't have a terminal.
	checkup.Flags().BoolVar(&o.ask, "ask", false, "offer fixes even outside a terminal")
	checkup.Flags().MarkHidden("ask")
	rootCmd.AddCommand(checkup)
}

func pageFlags(cmd *cobra.Command, o *checkupOptions) {
	cmd.Flags().StringVarP(&o.client, "client", "c", "", "name to put on the page")
	cmd.Flags().StringVarP(&o.file, "out", "o", "", "where to save the page (default: a dated file in this folder)")
	cmd.Flags().BoolVar(&o.withNet, "net", false, "add the network checks and speed test to the page")
	cmd.Flags().BoolVar(&o.noOpen, "no-open", false, "save the page without opening it")
}

func runCheckup(cmd *cobra.Command, o checkupOptions) error {
	out := cmd.OutOrStdout()
	fmt.Fprint(out, "Checking this computer. Looking for updates can take a minute.\n\n")
	r := &results{out: out, all: o.all, number: !o.save && (o.ask || canAsk(out))}
	groups := checkGroups(cmd.Context(), r)
	found := allRows(groups)
	fmt.Fprintf(out, "\n%s\n", r.conclusion(found))

	if o.withNet {
		fmt.Fprint(out, "\nNetwork\n\n")
		ctx, cancel := context.WithTimeout(cmd.Context(), checkupTimeout)
		groups = append(groups, reportGroup{"Network", checkNet(ctx, true, func(f []finding) { printFindings(out, f) })})
		cancel()
	}
	before := rememberQuietly(out, o.by, allRows(groups))
	if !o.save {
		if before != nil {
			fmt.Fprintf(out, "To see what changed since %s: sef history\n", before.When.Format(dayFormat))
		}
		if !o.all {
			fmt.Fprintln(out, "To see everything: sef checkup --all")
		}
		if r.number {
			offerFixes(cmd, bufio.NewReader(cmd.InOrStdin()), out, r.helpful)
		}
		return nil
	}
	data := newReport(o.client, time.Now(), groups)
	if before != nil {
		data.Changes, data.ChangesTitle = sinceThen(before.Rows, allRows(groups)), sinceTitle(*before)
	}
	path, err := saveReport(o.file, data)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\nSaved %s\n", path)
	if o.noOpen {
		return nil
	}
	return openFile(path)
}

// checkGroups runs everything that goes on a page about this computer.
func checkGroups(ctx context.Context, r *results) []reportGroup {
	return checkBoth(ctx, r, checkupChecks, securityChecks)
}

// slowCheck asks a server which updates there are. That can take longer than everything
// else together, so it starts first and shows last.
const slowCheck = "Updates"

func checkBoth(ctx context.Context, r *results, computer, security []check) []reportGroup {
	var quick, slow []check
	for _, c := range computer {
		if c.name == slowCheck {
			slow = append(slow, c)
		} else {
			quick = append(quick, c)
		}
	}
	late := make(chan []finding, 1)
	go func() { late <- checkFor(ctx, slow, func([]finding) {}) }()

	rows := r.run(ctx, quick)
	if r.all {
		fmt.Fprint(r.out, "\nSecurity\n\n")
	}
	safety := r.run(ctx, security)
	if r.all {
		fmt.Fprintln(r.out)
	}
	r.waiting = []string{slowCheck}
	r.wait()
	found := <-late
	r.show(found)
	return []reportGroup{{"This computer", append(rows, found...)}, {"Security", safety}}
}

func judgeDisk(free, total int64) finding {
	f := finding{Name: "Disk", Value: fmt.Sprintf("%s free of %s", ui.Size(free), ui.Size(total))}
	switch share := float64(free) / float64(total); {
	case share < 0.10:
		f.Status, f.Advice = bad, "Almost full, which slows everything down. Move or delete big files."
	case share < 0.20:
		f.Status, f.Advice = warn, "Getting full. Clear out what you don't need before it slows things down."
	}
	if f.Status != good {
		f.Run = "sef space"
	}
	return f
}

// addUpTimeout is how long a checkup spends adding up personal files.
const addUpTimeout = 45 * time.Second

// checkPersonal adds up the standard folders only. Their names give nothing away in
// a report, and skipping the rest keeps this quick.
func checkPersonal(ctx context.Context) ([]finding, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, addUpTimeout)
	defer cancel()
	f := finding{Name: "Personal files", Status: info}
	done := make(chan []spaceItem, 1)
	go func() {
		s := newScanner(ctx, home)
		var folders []spaceItem
		for _, dir := range personalFolders() {
			if inside, err := s.look(dir, false); err == nil {
				folders = append(folders, sumUp(dir, inside))
			}
		}
		done <- folders
	}()
	// Reading a folder can hang while a permission question is open, so don't rely
	// on the scan to stop by itself.
	select {
	case <-ctx.Done():
	case folders := <-done:
		if ctx.Err() == nil {
			f.Value = biggestFolders(folders)
			if f.Value == "" {
				return nil, nil
			}
			return []finding{f}, nil
		}
	}
	f.Value, f.Status, f.Run = "Too many to add up quickly", unknown, "sef space"
	return []finding{f}, nil
}

func biggestFolders(folders []spaceItem) string {
	bySize(folders)
	var parts []string
	for _, folder := range folders[:min(3, len(folders))] {
		if folder.size > 0 {
			parts = append(parts, filepath.Base(folder.path)+" "+ui.Size(folder.size))
		}
	}
	return strings.Join(parts, ", ")
}

func checkStartup(ctx context.Context) ([]finding, error) {
	items, err := startupItems(ctx)
	if err != nil {
		return nil, err
	}
	on := 0
	for _, item := range items {
		if item.on {
			on++
		}
	}
	return []finding{judgeStartup(on)}, nil
}

func judgeStartup(on int) finding {
	if on == 0 {
		return finding{Name: "Startup", Value: "Nothing extra opens at startup"}
	}
	f := finding{Name: "Startup", Value: count(on, "item") + " set to open at startup"}
	if on >= 10 {
		f.Status, f.Run = warn, "sef startup"
		f.Advice = "Turn off the ones you don't need, so the computer starts faster."
	}
	return f
}

// judgeMemory takes how tight memory is, as the system reports it, and how much
// has spilled over to the disk.
func judgeMemory(total, spilled int64, tight status) finding {
	// Memory is sold in powers of two, so 16 GB should not read as 17.2 GB.
	f := finding{Name: "Memory", Value: fmt.Sprintf("%.0f GB", float64(total)/(1<<30)), Status: tight}
	if spilled >= total/2 {
		f.Value += fmt.Sprintf(", with %s more spilled onto the disk", ui.Size(spilled))
		f.Status = max(tight, warn)
	}
	if f.Status != good {
		f.Advice = "Close apps you aren't using, or restart. If this keeps happening, the computer needs more memory for how it's used."
	}
	return f
}

func judgeBattery(health, cycles int) finding {
	f := finding{Name: "Battery", Value: fmt.Sprintf("Holds %d%% of its original charge", health)}
	if cycles > 0 {
		f.Value += fmt.Sprintf(", %d charge cycles", cycles)
	}
	switch {
	case health < 60:
		f.Status, f.Advice = bad, "Worn out. Replace the battery."
	case health < 80:
		f.Status, f.Advice = warn, "Wearing out. Plan on replacing it if it dies too quickly."
	}
	return f
}

func judgeUpdates(count int) finding {
	switch count {
	case 0:
		return finding{Name: "Updates", Value: "Up to date"}
	case 1:
		return finding{Name: "Updates", Value: "1 waiting", Status: warn, Advice: "Install it when you have time for a restart."}
	}
	return finding{Name: "Updates", Value: fmt.Sprintf("%d waiting", count), Status: warn, Advice: "Install them when you have time for a restart."}
}

func judgeUptime(up time.Duration) finding {
	days := int(up.Hours() / 24)
	f := finding{Name: "Last restart"}
	switch days {
	case 0:
		f.Value = "Within the last day"
	case 1:
		f.Value = "1 day ago"
	default:
		f.Value = fmt.Sprintf("%d days ago", days)
	}
	if days >= 14 {
		f.Status, f.Advice = warn, "Restart it. That alone often fixes slowness."
	}
	return f
}

// process is one running program. CPU is a share of the whole computer, 0 to 100.
type process struct {
	name   string
	cpu    float64
	memory int64
}

func checkProcesses(ctx context.Context) ([]finding, error) {
	running, err := runningApps(ctx)
	return judgeProcesses(running), err
}

// addUpApps adds up processes that belong to the same app.
func addUpApps(running []process) []*process {
	byName := map[string]*process{}
	var apps []*process
	for _, p := range running {
		app := byName[p.name]
		if app == nil {
			app = &process{name: p.name}
			byName[p.name] = app
			apps = append(apps, app)
		}
		app.cpu += p.cpu
		app.memory += p.memory
	}
	return apps
}

// judgeProcesses names the apps that use the most.
func judgeProcesses(running []process) []finding {
	apps := addUpApps(running)
	if len(apps) == 0 {
		return nil
	}
	top := func(name string, more func(a, b *process) bool, show func(*process) string) finding {
		sort.SliceStable(apps, func(i, j int) bool { return more(apps[i], apps[j]) })
		var parts []string
		for _, app := range apps[:min(3, len(apps))] {
			if text := show(app); text != "" {
				parts = append(parts, app.name+" "+text)
			}
		}
		if len(parts) == 0 {
			parts = []string{"Nothing much"}
		}
		return finding{Name: name, Value: strings.Join(parts, ", "), Status: info}
	}
	busiest := top("Busiest apps",
		func(a, b *process) bool { return a.cpu > b.cpu },
		func(p *process) string {
			if p.cpu < 1 {
				return ""
			}
			return fmt.Sprintf("%.0f%%", math.Min(p.cpu, 100))
		})
	if apps[0].cpu >= 40 {
		busiest.Status = warn
		busiest.Advice = apps[0].name + " is working the computer hard. If you aren't using it, quit it."
	}
	biggest := top("Most memory",
		func(a, b *process) bool { return a.memory > b.memory },
		func(p *process) string { return ui.Size(p.memory) })
	return []finding{busiest, biggest}
}
