package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// fix is one thing repair knows how to do. Each OS lists its own in repair_<os>.go.
type fix struct {
	name  string
	about string
	steps []step
}

type step struct {
	command []string
	// mayFail is for commands whose exit code is not a real failure.
	mayFail bool
}

func init() {
	var dryRun bool

	var names []string
	var list strings.Builder
	for _, f := range fixes {
		names = append(names, f.name)
		fmt.Fprintf(&list, "  %-10s %s\n", f.name, f.about)
	}

	repair := &cobra.Command{
		Use:       "repair [fix...]",
		Short:     "Fix common computer problems",
		Long:      "Fix common computer problems. Run it alone to see the fixes.\n\nFixes:\n" + list.String(),
		ValidArgs: names,
		Args:      cobra.OnlyValidArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Pick what to fix, for example: sef repair dns\n\n%s", list.String())
				return nil
			}
			var errs []error
			for _, name := range args {
				if err := runFix(cmd, name, dryRun); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", name, err))
				}
			}
			return errors.Join(errs...)
		},
	}
	repair.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show the commands without running them")
	rootCmd.AddCommand(repair)
}

func runFix(cmd *cobra.Command, name string, dryRun bool) error {
	for _, f := range fixes {
		if f.name != name {
			continue
		}
		for _, s := range f.steps {
			fmt.Fprintln(cmd.OutOrStdout(), "→", strings.Join(s.command, " "))
			if dryRun {
				continue
			}
			c := exec.Command(s.command[0], s.command[1:]...)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()
			err := c.Run()
			var exit *exec.ExitError
			if s.mayFail && errors.As(err, &exit) {
				continue
			}
			if err != nil {
				return err
			}
		}
		if !dryRun {
			fmt.Fprintln(cmd.OutOrStdout(), "✓", name)
		}
	}
	return nil
}
