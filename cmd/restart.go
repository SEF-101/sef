package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// restartWay is one place to restart into. Each system has its own in restart_<os>.go.
type restartWay struct {
	name, about string
	words       []string // other names for it
	// steps are what the person does themselves, before or after.
	steps []string
	// ask is the question before run, which starts it. shown is what run does, for --dry-run.
	ask, shown string
	run        func(context.Context) error
}

func init() {
	var dryRun, yes bool
	cmd := &cobra.Command{
		Use:   "restart [bios | safe | recovery]",
		Short: "Restart, or restart into the BIOS, safe mode or recovery",
		Long: "Restart into the screen you need, without guessing which key to hold. When a computer only\n" +
			"allows that with a key or button, it says which one. It asks before restarting.\n\n" + restartList(restartWays()),
		Example: "  sef restart\n  sef restart bios\n  sef restart safe",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "normal"
			if len(args) > 0 {
				name = strings.ToLower(args[0])
			}
			ways := restartWays()
			i := slices.IndexFunc(ways, func(w restartWay) bool { return w.name == name || slices.Contains(w.words, name) })
			if i < 0 {
				return fmt.Errorf("can't restart into %q. Pick one of these:\n%s", name, restartList(ways))
			}
			way, out := ways[i], cmd.OutOrStdout()
			for n, step := range way.steps {
				fmt.Fprintf(out, "%d. %s\n", n+1, step)
			}
			if len(way.steps) > 0 {
				fmt.Fprintln(out)
			}
			if way.run == nil {
				return nil
			}
			if dryRun {
				fmt.Fprintf(out, "Dry run: nothing was restarted. It would run: %s\n", way.shown)
				return nil
			}
			if len(way.steps) > 0 && !yes {
				fmt.Fprintln(out, "Take a photo of these steps, because this window will close.")
			}
			if len(args) == 0 && !yes {
				fmt.Fprint(out, "This is a plain restart. For the BIOS, safe mode or recovery: sef restart --help\n\n")
			}
			if !yes && !ui.Confirm(bufio.NewReader(cmd.InOrStdin()), out, "Save your work first. "+way.ask) {
				fmt.Fprintln(out, "Nothing was restarted.")
				return nil
			}
			return way.run(cmd.Context())
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what it would do without restarting")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "restart without asking")
	rootCmd.AddCommand(cmd)
}

func restartList(ways []restartWay) string {
	var list strings.Builder
	for _, w := range ways {
		fmt.Fprintf(&list, "  %-10s %s\n", w.name, w.about)
	}
	return strings.TrimRight(list.String(), "\n")
}

// running makes a way's run and shown from one program.
func running(w restartWay, name string, args ...string) restartWay {
	w.shown = strings.Join(append([]string{name}, args...), " ")
	w.run = func(ctx context.Context) error { return tryRestart(ctx, name, args...) }
	return w
}

func tryRestart(ctx context.Context, name string, args ...string) error {
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin = os.Stdin // Linux may ask for a password, on the terminal itself
	text, err := c.CombinedOutput()
	if err == nil {
		return nil
	}
	hint := ""
	if runtime.GOOS == "darwin" {
		hint = ". Use the Apple menu instead"
	}
	return fmt.Errorf("it didn't work: %s%s", lastLines(string(text)+"\n"+err.Error(), 2), hint)
}
