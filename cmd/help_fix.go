package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

// canHelp says whether sef can do something about a problem, or only give advice.
func canHelp(f finding) bool {
	if f.Status != warn && f.Status != bad {
		return false
	}
	if f.Run != "" || f.Name == "Updates" && updatesPage != "" && !overRemote() {
		return true
	}
	_, ok := secureFixFor(f, overRemote())
	return ok
}

// canAsk is when someone is there to answer.
func canAsk(out io.Writer) bool {
	file, ok := out.(*os.File)
	return ok && term.IsTerminal(file.Fd()) && term.IsTerminal(os.Stdin.Fd())
}

// offerFixes lets the person pick problems by number until they've had enough.
func offerFixes(cmd *cobra.Command, in *bufio.Reader, out io.Writer, problems []finding) {
	done := make([]bool, len(problems))
	for slices.Contains(done, false) {
		question := "\nFix any now? Type their numbers, or press Enter to leave:"
		if slices.Contains(done, true) {
			question = "\nAny others? Type their numbers, or press Enter to leave:"
		}
		picked := pickNumbers(in, out, question, len(problems))
		if len(picked) == 0 {
			return
		}
		// Security fixes go together, so they only ask for the password once.
		var security []finding
		for _, i := range picked {
			f := problems[i]
			done[i] = true
			var err error
			switch {
			case f.Run != "":
				fmt.Fprintf(out, "\n%s: %s\n\n", f.Name, f.Run)
				err = runCommand(cmd, in, f.Run)
			case f.Name == "Updates":
				fmt.Fprintln(out, "\nOpening the page for updates.")
				err = openFile(updatesPage)
			default:
				security = append(security, f)
			}
			if err != nil {
				fmt.Fprintln(out, "Problem:", err)
			}
		}
		if len(security) > 0 {
			if _, _, err := fixSecurity(cmd.Context(), in, out, security, false, false); err != nil {
				fmt.Fprintln(out, "Problem:", err)
			}
		}
	}
}

// runCommand runs another sef command, written the way a person would type it.
func runCommand(cmd *cobra.Command, in io.Reader, text string) error {
	other, args, err := rootCmd.Find(strings.Fields(strings.TrimPrefix(text, "sef ")))
	if err != nil {
		return err
	}
	if err := other.ParseFlags(args); err != nil {
		return err
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	other.SetContext(ctx)
	other.SetIn(in) // what's already typed is in there
	return other.RunE(other, other.Flags().Args())
}
