package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SEF-101/sef/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/spf13/cobra"
)

const (
	liveApps = 6   // how many apps to list
	livePast = 300 // how many seconds the graphs remember
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "live",
		Short: "Watch the processor, memory, disk and internet as they work",
		Long: "Show how busy the computer is, every second, and which apps are using it. Press Esc to\n" +
			"leave. Without a terminal it prints one reading and stops.\n\n" +
			"Disk and internet show the busiest drive and connection.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
				return printReading(cmd.Context(), cmd.OutOrStdout())
			}
			_, err := tea.NewProgram(live{ctx: cmd.Context(), meter: &meter{}, width: 80, height: 24, paint: ui.NewPainter(os.Stdout)},
				tea.WithAltScreen(), tea.WithContext(cmd.Context())).Run()
			return err
		},
	})
}

// reading is how busy the computer was over the last second. Speeds are bytes a second.
type reading struct {
	cpu                       float64 // percent
	memoryUsed, memory        int64
	diskRead, diskWrite       float64
	down, up                  float64
	diskErr, netErr, firstOne bool
}

// flow is how many bytes went each way so far.
type flow struct{ in, out uint64 }

// meter works out speeds from counters that only go up.
type meter struct {
	when        time.Time
	disks, nets map[string]flow
}

func (m *meter) read(ctx context.Context) (reading, error) {
	var r reading
	busy, err := cpu.PercentWithContext(ctx, 0, false) // since the last call
	if err != nil || len(busy) == 0 {
		return r, fmt.Errorf("couldn't read how busy the processor is: %w", err)
	}
	memory, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return r, fmt.Errorf("couldn't read the memory: %w", err)
	}
	r.cpu, r.memory, r.memoryUsed = busy[0], int64(memory.Total), int64(memory.Total-min(memory.Total, memory.Available))

	disks, nets := map[string]flow{}, map[string]flow{}
	drives, err := disk.IOCountersWithContext(ctx)
	r.diskErr = err != nil || len(drives) == 0
	for name, d := range drives {
		disks[name] = flow{d.ReadBytes, d.WriteBytes}
	}
	cards, err := net.IOCountersWithContext(ctx, true)
	r.netErr = err != nil
	for _, c := range cards {
		if name := strings.ToLower(c.Name); name != "lo" && name != "lo0" && !strings.Contains(name, "loopback") {
			nets[c.Name] = flow{c.BytesRecv, c.BytesSent}
		}
	}
	now := time.Now()
	r.firstOne = m.when.IsZero()
	if seconds := now.Sub(m.when).Seconds(); !r.firstOne && seconds > 0 {
		r.diskRead, r.diskWrite = fastest(m.disks, disks, seconds)
		r.down, r.up = fastest(m.nets, nets, seconds)
	}
	m.when, m.disks, m.nets = now, disks, nets
	return r, nil
}

// fastest is the speed of the busiest one. Adding them all up would count some twice,
// such as a drive and its parts, or a VPN and the Wi-Fi it goes through.
func fastest(before, after map[string]flow, seconds float64) (in, out float64) {
	for name, now := range after {
		old, ok := before[name]
		if !ok || now.in < old.in || now.out < old.out { // new, or it started over
			continue
		}
		i, o := float64(now.in-old.in)/seconds, float64(now.out-old.out)/seconds
		if i+o > in+out {
			in, out = i, o
		}
	}
	return in, out
}

func busiestApps(ctx context.Context) ([]*process, error) {
	running, err := runningApps(ctx)
	apps := addUpApps(running)
	slices.SortStableFunc(apps, func(a, b *process) int {
		switch {
		case a.cpu > b.cpu:
			return -1
		case a.cpu < b.cpu:
			return 1
		}
		return 0
	})
	return apps[:min(liveApps, len(apps))], err
}

func speed(bytes float64) string { return ui.Size(int64(bytes)) + "/s" }

func printReading(ctx context.Context, out io.Writer) error {
	m := &meter{}
	if _, err := m.read(ctx); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
	}
	r, err := m.read(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Processor  %.0f%%\nMemory     %s of %s\n", r.cpu, ui.Size(r.memoryUsed), ui.Size(r.memory))
	if !r.diskErr {
		fmt.Fprintf(out, "Disk       reading %s, writing %s\n", speed(r.diskRead), speed(r.diskWrite))
	}
	if !r.netErr {
		fmt.Fprintf(out, "Internet   down %s, up %s\n", speed(r.down), speed(r.up))
	}
	apps, err := busiestApps(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nBusiest apps")
	for _, app := range apps {
		fmt.Fprintln(out, " ", appLine(app))
	}
	return nil
}

func appLine(app *process) string {
	name := app.name
	if utf8.RuneCountInString(name) > 24 {
		name = string([]rune(name)[:23]) + "…"
	}
	return fmt.Sprintf("%-24s %3.0f%%  %9s", name, min(app.cpu, 100), ui.Size(app.memory))
}

// live is the moving screen.
type live struct {
	ctx           context.Context
	meter         *meter
	past          []reading
	apps          []*process
	err           error
	width, height int
	quit          bool
	paint         ui.Painter
}

type (
	newReading struct {
		reading
		err error
	}
	newApps []*process
)

func (l live) Init() tea.Cmd { return tea.Batch(l.measure(0), l.look(0)) }

func (l live) measure(wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg {
		r, err := l.meter.read(l.ctx)
		return newReading{r, err}
	})
}

// look is slower than the rest on some systems, so it goes at its own pace.
func (l live) look(wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg {
		apps, _ := busiestApps(l.ctx) // the last list stays up if this fails
		return newApps(apps)
	})
}

func (l live) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		l.width, l.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q", "enter":
			l.quit = true
			return l, tea.Quit
		}
	case newReading:
		// The first one has nothing to compare with.
		if l.err = msg.err; l.err == nil && !msg.firstOne {
			l.past = append(l.past, msg.reading)
			l.past = l.past[max(0, len(l.past)-livePast):]
		}
		return l, l.measure(time.Second)
	case newApps:
		if len(msg) > 0 {
			l.apps = msg
		}
		return l, l.look(2 * time.Second)
	}
	return l, nil
}

func (l live) View() string {
	const blue, light, gray = "#3B82F6", "#5F98E7", "#7C7C88"
	if l.quit {
		return ""
	}
	if l.err != nil {
		return l.err.Error() + "\n\nEsc leaves"
	}
	if len(l.past) == 0 {
		return "Taking a first look.\n\nEsc leaves"
	}
	now := l.past[len(l.past)-1]
	wide := max(10, min(l.width-1, 100))
	values := func(get func(reading) float64) []float64 {
		var list []float64
		for _, r := range l.past {
			list = append(list, get(r))
		}
		return list
	}
	type section struct {
		title, text string
		values      []float64
		top         float64 // the value that fills the graph, or 0 for the highest so far
	}
	used := float64(now.memoryUsed) / float64(max(1, now.memory)) * 100
	sections := []section{
		{"Processor", fmt.Sprintf("%.0f%%", now.cpu), values(func(r reading) float64 { return r.cpu }), 100},
		{"Memory", fmt.Sprintf("%.0f%%  %s of %s", used, ui.Size(now.memoryUsed), ui.Size(now.memory)),
			values(func(r reading) float64 { return float64(r.memoryUsed) }), float64(now.memory)},
	}
	if !now.diskErr {
		sections = append(sections, section{"Disk", fmt.Sprintf("reading %s  writing %s", speed(now.diskRead), speed(now.diskWrite)),
			values(func(r reading) float64 { return r.diskRead + r.diskWrite }), 0})
	}
	if !now.netErr {
		sections = append(sections, section{"Internet", fmt.Sprintf("down %s  up %s", speed(now.down), speed(now.up)),
			values(func(r reading) float64 { return r.down + r.up }), 0})
	}
	// Each section has a title and a space. The apps and the keys need the rest.
	fixed := len(sections)*2 + 2
	apps := l.apps
	if l.height < fixed+len(sections)+liveApps+2 {
		apps = nil
	} else {
		fixed += liveApps + 2
	}
	tall := max(0, min(4, (l.height-fixed)/len(sections)))

	var lines []string
	for _, s := range sections {
		// Nothing below 100 KB a second looks busy.
		top := s.top
		if top == 0 {
			top = max(100_000, slices.Max(s.values))
		}
		lines = append(lines, l.paint.Text(blue, fmt.Sprintf("%-10s", s.title))+" "+cut(s.text, wide-11))
		for _, line := range graph(s.values, top, wide, tall) {
			lines = append(lines, l.paint.Text(light, line))
		}
		lines = append(lines, "")
	}
	if len(apps) > 0 {
		lines = append(lines, l.paint.Text(blue, "Busiest apps"))
		for _, app := range apps {
			lines = append(lines, cut("  "+appLine(app), wide))
		}
		lines = append(lines, "")
	}
	if room := max(1, l.height-1); len(lines) > room {
		lines = lines[:room]
	}
	return strings.Join(lines, "\n") + "\n" + l.paint.Text(gray, "Esc leaves")
}

func cut(text string, width int) string {
	if utf8.RuneCountInString(text) <= width || width < 1 {
		return text
	}
	return string([]rune(text)[:width-1]) + "…"
}

// graph draws values as columns, newest on the right.
func graph(values []float64, top float64, width, height int) []string {
	const steps = "▁▂▃▄▅▆▇█"
	values = values[max(0, len(values)-width):]
	lines := make([]string, height)
	for i := range lines {
		var line strings.Builder
		line.WriteString(strings.Repeat(" ", width-len(values)))
		below := float64(height - 1 - i)
		for _, v := range values {
			level := v/top*float64(height) - below // how full this row is
			switch {
			case level >= 1:
				line.WriteRune('█')
			case level > 0 || below == 0: // the bottom always shows a line
				line.WriteRune([]rune(steps)[max(0, min(7, int(level*8)))])
			default:
				line.WriteByte(' ')
			}
		}
		lines[i] = line.String()
	}
	return lines
}
