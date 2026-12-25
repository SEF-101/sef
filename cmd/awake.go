package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

func init() {
	var screen bool
	cmd := &cobra.Command{
		Use:   "awake [time | -- command]",
		Short: "Keep the computer from going to sleep",
		Long: "Keep the computer awake until you press Ctrl+C, for a time such as 2h or 45m, or until a\n" +
			"command finishes. The screen can still turn off, unless you add --screen.\n\n" +
			"It goes back to normal when sef stops, even if you just close the window. Closing a\n" +
			"laptop's lid or choosing Sleep still puts it to sleep.",
		Example: "  sef awake\n  sef awake 2h\n  sef awake 90m --screen\n  sef awake -- npm run build",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if cmd.ArgsLenAtDash() == 0 && len(args) > 0 {
				release, err := keepAwake(screen)
				if err != nil {
					return err
				}
				defer release()
				// Ctrl+C goes to the command too, and it decides what to do with it.
				c := exec.Command(args[0], args[1:]...)
				c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
				return c.Run()
			}
			var wait time.Duration
			if len(args) > 0 {
				var err error
				if wait, err = parseWait(strings.Join(args, " ")); err != nil {
					return err
				}
			}
			release, err := keepAwake(screen)
			if err != nil {
				return err
			}
			defer release()
			if wait == 0 {
				fmt.Fprintln(out, "Keeping the computer awake. Press Ctrl+C to stop.")
				<-ctx.Done()
			} else {
				end := time.Now().Add(wait)
				fmt.Fprintf(out, "Keeping the computer awake until %s. Press Ctrl+C to stop.\n", clock(end))
				countDown(ctx, term.IsTerminal(os.Stdout.Fd()), end, func(left string) { fmt.Fprintf(out, "\r  %-12s", left) })
			}
			fmt.Fprintln(out, "\nIt can sleep again.")
			return nil
		},
	}
	cmd.Flags().BoolVarP(&screen, "screen", "s", false, "keep the screen on too")
	rootCmd.AddCommand(cmd)
}

// parseWait reads times like 2h, 45m, 1h30m, 1.5 hours, or 30, which is minutes.
func parseWait(text string) (time.Duration, error) {
	wrong := fmt.Errorf("%q isn't a time. Try something like 45m, 2h or 1h30m", text)
	short := strings.ToLower(strings.ReplaceAll(text, " ", ""))
	if n, err := strconv.ParseFloat(short, 64); err == nil {
		short = strconv.FormatFloat(n, 'f', -1, 64) + "m"
	}
	for _, unit := range [][2]string{{"hours?|hrs?", "h"}, {"minutes?|mins?", "m"}, {"seconds?|secs?", "s"}} {
		short = regexp.MustCompile("("+unit[0]+")").ReplaceAllString(short, unit[1])
	}
	d, err := time.ParseDuration(short)
	if err != nil {
		return 0, wrong
	}
	if d <= 0 || d > 30*24*time.Hour {
		return 0, errors.New("the time has to be between a second and 30 days")
	}
	return d, nil
}

// clock is a time of day, with the date when it isn't today.
func clock(t time.Time) string {
	if now := time.Now(); t.YearDay() != now.YearDay() || t.Year() != now.Year() {
		return t.Format("January 2 at 3:04 PM")
	}
	return t.Format("3:04 PM")
}

// countDown waits until end, and shows the time left every second.
func countDown(ctx context.Context, show bool, end time.Time, draw func(string)) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		left := time.Until(end)
		if left <= 0 {
			return
		}
		if show {
			draw(left.Round(time.Second).String() + " left")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(left):
			return
		case <-tick.C:
		}
	}
}

// startHelper runs a program in the background until release. The program is told to
// leave when sef does, in case sef never gets to.
func startHelper(name string, args ...string) (release func(), err error) {
	c := exec.Command(name, args...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	select {
	case err := <-ended: // it should still be going
		return nil, fmt.Errorf("%s stopped right away: %v", name, err)
	case <-time.After(300 * time.Millisecond):
	}
	return func() {
		c.Process.Kill()
		<-ended
	}, nil
}
