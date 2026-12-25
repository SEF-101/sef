package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/spf13/cobra"
)

const (
	watchEvery = 5 * time.Second
	// Something has to go on this many looks in a row to count, so a hiccup doesn't.
	watchSlow  = 3
	watchDrops = 2
)

func init() {
	var last bool
	var length string
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Catch slowdowns and internet drops that come and go",
		Long: "Leave this running to catch a problem that isn't there when you look. It notes when the\n" +
			"internet drops, and whether it was the Wi-Fi, the router or the provider. It also notes\n" +
			"when the processor or memory is full, and which apps were using them.\n\n" +
			"It keeps the computer awake, and stops when you press Ctrl+C, or after --for. Everything\n" +
			"is saved as it happens. --last shows it again.",
		Example: "  sef watch\n  sef watch --for 8h\n  sef watch --last",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			path, err := watchPath()
			if err != nil {
				return err
			}
			if last {
				text, err := os.ReadFile(path)
				if errors.Is(err, fs.ErrNotExist) {
					fmt.Fprintln(out, "Nothing was watched yet. Start with: sef watch")
					return nil
				}
				fmt.Fprint(out, string(text))
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if length != "" {
				wait, err := parseWait(length)
				if err != nil {
					return err
				}
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, wait)
				defer cancel()
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			defer file.Close()
			return runWatch(ctx, io.MultiWriter(out, file), out)
		},
	}
	cmd.Flags().BoolVar(&last, "last", false, "show what the last watch found")
	cmd.Flags().StringVarP(&length, "for", "f", "", "stop by itself after this long, such as 8h")
	rootCmd.AddCommand(cmd)
}

// watchPath is next to the settings.
func watchPath() (string, error) {
	settings, err := config.Path()
	return filepath.Join(filepath.Dir(settings), "watch.txt"), err
}

func runWatch(ctx context.Context, both, screen io.Writer) error {
	fmt.Fprintf(both, "Watching since %s.\n", time.Now().Format("January 2 at 3:04 PM"))
	fmt.Fprintln(screen, "Press Ctrl+C to stop and see a summary.")
	if release, err := keepAwake(false); err != nil {
		fmt.Fprintln(screen, "Couldn't keep the computer awake, so it can't watch while it sleeps.")
	} else {
		defer release()
	}
	fmt.Fprintln(both)
	w := &watcher{
		start: time.Now(),
		apps:  func(byMemory bool) []string { return heaviestApps(ctx, byMemory) },
		blame: func() string { return whereItBroke(ctx) },
	}
	m := &meter{}
	if _, err := m.read(ctx); err != nil {
		return err
	}
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintf(both, "\n%s\n", w.summary(time.Now()))
			return nil
		case <-tick.C:
		}
		r, err := m.read(ctx)
		if ctx.Err() != nil {
			continue
		}
		if err != nil {
			return err
		}
		online := isOnline(ctx)
		if ctx.Err() != nil {
			continue
		}
		for _, line := range w.note(look{time.Now(), r.cpu, float64(r.memoryUsed) / float64(max(1, r.memory)) * 100, online}) {
			fmt.Fprintln(both, line)
		}
	}
}

// isOnline tries two big services at once by address, so it works without name lookups.
func isOnline(ctx context.Context) bool {
	answers := make(chan bool, 2)
	for _, address := range []string{"1.1.1.1:443", "8.8.8.8:443"} {
		go func() {
			conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
			if err == nil {
				conn.Close()
			}
			answers <- err == nil
		}()
	}
	return <-answers || <-answers
}

// whereItBroke asks the router while the internet is down.
func whereItBroke(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	n, err := currentNetwork(ctx)
	switch {
	case ctx.Err() != nil:
		return "Couldn't tell where it broke."
	case err != nil || n.router == "":
		return "The computer wasn't connected to any network, so it's the Wi-Fi or the cable."
	case len(n.pings) == 0:
		return "The router didn't answer, so it's the Wi-Fi, the cable or the router."
	}
	return "The router still answered, so it's the modem or the internet provider."
}

func heaviestApps(ctx context.Context, byMemory bool) []string {
	running, err := runningApps(ctx)
	if err != nil {
		return nil
	}
	apps := addUpApps(running)
	slices.SortStableFunc(apps, func(a, b *process) int {
		if byMemory {
			return int(min(1, max(-1, b.memory-a.memory)))
		}
		return int(min(1, max(-1, (b.cpu-a.cpu)*1000)))
	})
	var names []string
	for _, app := range apps[:min(3, len(apps))] {
		names = append(names, app.name)
	}
	return names
}

// look is what the computer was like at one moment, in percent.
type look struct {
	when        time.Time
	cpu, memory float64
	online      bool
}

// trouble is one kind of problem, over the whole watch.
type trouble struct {
	count, streak, calm int
	since               time.Time // when the current one started
	on                  bool
	total               time.Duration
	apps                map[string]int
}

// watcher turns looks into notes. It doesn't look at the computer itself.
type watcher struct {
	start, last           time.Time
	slept                 time.Duration
	apps                  func(byMemory bool) []string
	blame                 func() string
	offline, busy, filled trouble
	broke                 map[string]int // what was to blame, and how often
}

func (w *watcher) note(l look) []string {
	var lines []string
	say := func(text string) { lines = append(lines, l.when.Format("Jan 2 3:04:05 PM")+"  "+text) }
	if gap := l.when.Sub(w.last); !w.last.IsZero() && gap > time.Minute {
		// Whatever was going on, nobody saw the end of it.
		w.slept += gap
		for _, t := range []*trouble{&w.offline, &w.busy, &w.filled} {
			t.close(w.last)
		}
		say("The computer was asleep for " + lasted(gap) + ".")
	}
	w.last = l.when
	if started, ended := w.offline.update(!l.online, l.online, watchDrops, l.when); started {
		blame := w.blame()
		if w.broke == nil {
			w.broke = map[string]int{}
		}
		w.broke[blame]++
		say("The internet dropped. " + blame)
	} else if ended > 0 {
		say("The internet came back after " + lasted(ended) + ".")
	}
	hot := func(t *trouble, value, high, low float64, byMemory bool, start, end string) {
		if started, ended := t.update(value >= high, value < low, watchSlow, l.when); started {
			names := w.apps(byMemory)
			if t.apps == nil {
				t.apps = map[string]int{}
			}
			if len(names) > 0 {
				t.apps[names[0]]++
				start += " Using the most: " + strings.Join(names, ", ") + "."
			}
			say(start)
		} else if ended > 0 {
			say(end + " after " + lasted(ended) + ".")
		}
	}
	hot(&w.busy, l.cpu, 90, 70, false, "The processor is full.", "The processor calmed down")
	hot(&w.filled, l.memory, 95, 90, true, "The memory is almost full.", "The memory has room again")
	return lines
}

// update counts looks in a row. Started is true once, and ended is how long it lasted.
func (t *trouble) update(bad, fine bool, need int, now time.Time) (started bool, ended time.Duration) {
	if !t.on {
		if !bad {
			t.streak = 0
			return false, 0
		}
		if t.streak++; t.streak == 1 {
			t.since = now
		}
		if t.streak < need {
			return false, 0
		}
		t.on, t.calm = true, 0
		t.count++
		return true, 0
	}
	if !fine {
		t.calm = 0
		return false, 0
	}
	if t.calm++; t.calm < 2 { // one good look can be luck
		return false, 0
	}
	return false, t.close(now)
}

func (t *trouble) close(now time.Time) time.Duration {
	t.streak = 0
	if !t.on {
		return 0
	}
	t.on = false
	long := max(time.Second, now.Sub(t.since))
	t.total += long
	return long
}

func (w *watcher) summary(now time.Time) string {
	for _, t := range []*trouble{&w.offline, &w.busy, &w.filled} {
		t.close(now)
	}
	lines := []string{"Watched for " + lasted(now.Sub(w.start)-w.slept) + "."}
	times := func(n int) string {
		if n == 1 {
			return "once"
		}
		return fmt.Sprintf("%d times", n)
	}
	most := func(counts map[string]int) (best string) {
		for name, n := range counts {
			if n > counts[best] || n == counts[best] && name < best {
				best = name
			}
		}
		return best
	}
	if t := w.offline; t.count > 0 {
		lines = append(lines, fmt.Sprintf("The internet dropped %s, for %s in all.", times(t.count), lasted(t.total)))
		if len(w.broke) == 1 {
			lines = append(lines, "  "+most(w.broke))
		} else {
			lines = append(lines, "  Most often: "+most(w.broke))
		}
	}
	for _, s := range []struct {
		t    trouble
		what string
	}{{w.busy, "The processor was full"}, {w.filled, "The memory was almost full"}} {
		if s.t.count == 0 {
			continue
		}
		line := fmt.Sprintf("%s %s, for %s in all", s.what, times(s.t.count), lasted(s.t.total))
		if app := most(s.t.apps); app != "" {
			line += ", mostly because of " + app
		}
		lines = append(lines, line+".")
	}
	if len(lines) == 1 {
		lines = append(lines, "The internet stayed up, and the processor and memory were never full.")
	}
	return strings.Join(lines, "\n")
}

// lasted says how long something took, roughly.
func lasted(d time.Duration) string {
	switch d = max(time.Second, d.Round(time.Second)); {
	case d < time.Minute:
		return count(int(d.Seconds()), "second")
	case d < time.Hour:
		return count(int(d.Round(time.Minute).Minutes()), "minute")
	}
	d = d.Round(time.Minute)
	text := count(int(d.Hours()), "hour")
	if minutes := int(d.Minutes()) % 60; minutes > 0 {
		text += " " + count(minutes, "minute")
	}
	return text
}
