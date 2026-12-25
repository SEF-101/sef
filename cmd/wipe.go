package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"runtime"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// wipeStep is something a person does before giving a computer away.
type wipeStep struct{ name, what string }

func init() {
	var list, noOpen bool

	wipe := &cobra.Command{
		Use:   "wipe",
		Short: "Get a computer ready to sell, give away or recycle",
		Long: "Go through what to do before a computer leaves: save what matters, sign out, and erase it\n" +
			"the right way. When everything is done, it opens the system's own screen for erasing.\n\n" +
			"sef never erases anything itself.",
		Example: "  sef wipe\n  sef wipe --list",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(wipeChecks) == 0 {
				return fmt.Errorf("wipe does not work on %s yet", runtime.GOOS)
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			fmt.Fprint(out, "Checking this computer. Nothing gets erased by sef.\n\n")
			found := checkFor(ctx, wipeChecks, func(f []finding) { printFindings(out, f) })
			steps, eraser := wipeSteps(found)
			fmt.Fprintln(out)
			if list {
				for i, step := range steps {
					fmt.Fprintf(out, "%d. %s\n   %s\n", i+1, step.name, step.what)
				}
				fmt.Fprintf(out, "%d. Erase it\n   %s\n", len(steps)+1, eraser.what)
				return nil
			}

			in := bufio.NewReader(cmd.InOrStdin())
			var left []wipeStep
			for i, step := range steps {
				fmt.Fprintf(out, "%d of %d: %s\n  %s\n", i+1, len(steps)+1, step.name, step.what)
				if !ui.Confirm(in, out, "  Done?") {
					left = append(left, step)
				}
				fmt.Fprintln(out)
			}
			if len(left) > 0 {
				fmt.Fprintln(out, "Not ready to erase yet. Still to do:")
				for _, step := range left {
					fmt.Fprintln(out, "  "+step.name)
				}
				fmt.Fprintln(out, "\nRun sef wipe again when they're done.")
				return nil
			}
			fmt.Fprintf(out, "%d of %d: Erase it\n  %s\n", len(steps)+1, len(steps)+1, eraser.what)
			if eraser.page == "" || noOpen {
				return nil
			}
			fmt.Fprintln(out, "  Erasing can't be undone, and it only starts once you confirm it on that screen.")
			if !ui.Confirm(in, out, "  Open the screen for erasing?") {
				fmt.Fprintln(out, "Nothing was opened.")
				return nil
			}
			if err := openFile(eraser.page); err != nil {
				return errors.New("couldn't open it. Follow the steps above instead")
			}
			return nil
		},
	}
	wipe.Flags().BoolVarP(&list, "list", "l", false, "show the whole list without asking about each step")
	wipe.Flags().BoolVar(&noOpen, "no-open", false, "don't offer to open the screen for erasing")
	rootCmd.AddCommand(wipe)
}

// eraseWay is how to erase this computer, and the page where that starts, if it has one.
type eraseWay struct{ what, page string }

// savingSteps come first on every computer.
var savingSteps = []wipeStep{
	{"Save your files", "Copy everything you want to keep, then open a few files from the copy to be sure. sef move lists the folders."},
	{"Save your sign-ins", "Make sure passwords and sign-in codes work on another device."},
	{"Free up licenses", "Sign out of apps that only allow a few computers, such as Adobe and Microsoft 365."},
	{"Unplug other drives", "Take out USB drives, memory cards and backup disks, so they can't be erased by mistake."},
}

// lastSteps are easier before the computer is gone.
var lastSteps = []wipeStep{
	{"Write down the serial number", "It proves which computer you sold. sef specs shows it."},
}

func findingNamed(found []finding, name string) finding {
	for _, f := range found {
		if f.Name == name {
			return f
		}
	}
	return finding{Status: unknown}
}
