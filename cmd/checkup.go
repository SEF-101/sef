package cmd

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// Checking for updates is the slow part and can take half a minute.
const checkupTimeout = 90 * time.Second

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "checkup",
		Short: "Check this computer's health and what is slowing it down",
		Long: "Check disk space, memory, battery, security, updates, crashes, what opens at startup,\n" +
			"and which apps are using the most. It only looks: nothing on the computer is changed.\n" +
			"The result is kept on this computer for sef history.\n\n" +
			"On a Mac, your terminal may ask for permission to look in your folders and to\n" +
			"control System Events, which keeps the list of login items.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(checkupChecks) == 0 {
				return fmt.Errorf("checkup does not work on %s yet", runtime.GOOS)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), checkupTimeout)
			defer cancel()
			out := cmd.OutOrStdout()
			fmt.Fprint(out, "Checking this computer. Looking for updates can take a minute.\n\n")
			found := runChecks(ctx, checkupChecks, func(f []finding) { printFindings(out, f) })
			fmt.Fprintf(out, "\n%s\n", summary(found))
			if before := rememberQuietly(out, "checkup", found); before != nil {
				fmt.Fprintf(out, "To see what changed since %s: sef history\n", before.When.Format(dayFormat))
			}
			return nil
		},
	})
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

// judgeProcesses adds up processes by app and names the biggest users.
func judgeProcesses(running []process) []finding {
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
	if len(apps) == 0 {
		return nil
	}
	top := func(name string, more func(a, b *process) bool, show func(*process) string) finding {
		sort.SliceStable(apps, func(i, j int) bool { return more(apps[i], apps[j]) })
		var parts []string
		for _, app := range apps[:min(3, len(apps))] {
			parts = append(parts, app.name+" "+show(app))
		}
		return finding{Name: name, Value: strings.Join(parts, ", "), Status: info}
	}
	busiest := top("Busiest apps",
		func(a, b *process) bool { return a.cpu > b.cpu },
		func(p *process) string { return fmt.Sprintf("%.0f%%", math.Min(p.cpu, 100)) })
	if apps[0].cpu >= 40 {
		busiest.Status = warn
		busiest.Advice = apps[0].name + " is working the computer hard. If you aren't using it, quit it."
	}
	biggest := top("Most memory",
		func(a, b *process) bool { return a.memory > b.memory },
		func(p *process) string { return ui.Size(p.memory) })
	return []finding{busiest, biggest}
}
