package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// secureFix is how to solve one problem from the security checks: with a script that
// runs as an administrator, or on a settings page that only the person can use.
type secureFix struct {
	ask    string
	script string
	page   string
	// careful fixes can lock someone out, so --yes doesn't cover them.
	careful bool
}

func init() {
	var dryRun, yes bool

	secure := &cobra.Command{
		Use:   "secure",
		Short: "Fix security problems, one question at a time",
		Long: "Run the security checks and offer to fix each problem. Some fixes happen right away,\n" +
			"and others open the settings page where you make the change yourself. Then it checks\n" +
			"again to make sure.\n\n" +
			"--yes turns protections on without asking. It still asks before turning off remote\n" +
			"access or automatic sign-in, and doesn't open any pages.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			fmt.Fprint(out, "Checking this computer's protection.\n\n")
			r := &results{out: out, quiet: true}
			found := r.run(ctx, securityChecks)
			fmt.Fprintln(out, r.conclusion(found))
			_, _, err := fixSecurity(ctx, bufio.NewReader(cmd.InOrStdin()), out, found, dryRun, yes)
			return err
		},
	}
	secure.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what it would offer without asking or changing anything")
	secure.Flags().BoolVarP(&yes, "yes", "y", false, "turn protections on without asking")
	rootCmd.AddCommand(secure)
}

// fixSecurity offers to fix each problem, then checks again. It returns the names of
// what got fixed and the new findings.
func fixSecurity(ctx context.Context, in *bufio.Reader, out io.Writer, found []finding, dryRun, yes bool) ([]string, []finding, error) {
	var chosen []secureFix
	opened := false
	for _, f := range found {
		if f.Status != warn && f.Status != bad {
			continue
		}
		fix, ok := secureFixFor(f, overRemote())
		fmt.Fprintf(out, "\n%s: %s\n", f.Name, f.Value)
		switch {
		case ok && dryRun && fix.script != "":
			fmt.Fprintln(out, "  sef would ask:", fix.ask)
		case !ok, dryRun, yes && fix.page != "":
			fmt.Fprintln(out, "  This one is up to you.", f.Advice)
		case fix.page != "":
			fmt.Fprintln(out, " ", f.Advice)
			if ui.Confirm(in, out, "  Open that page?") {
				opened = true
				if err := openFile(fix.page); err != nil {
					fmt.Fprintln(out, "  Couldn't open it:", err)
				}
				fmt.Fprint(out, "  Press Enter when you're done there. ")
				in.ReadString('\n')
			}
		case yes && !fix.careful:
			fmt.Fprintln(out, "  Will fix this.")
			chosen = append(chosen, fix)
		case ui.Confirm(in, out, "  "+fix.ask):
			chosen = append(chosen, fix)
		}
	}
	if dryRun {
		fmt.Fprintln(out, "\nDry run: nothing was changed.")
		return nil, found, nil
	}
	if len(chosen) == 0 && !opened {
		fmt.Fprintln(out, "\nNothing about security was changed.")
		return nil, found, nil
	}

	var err error
	if len(chosen) > 0 {
		var scripts []string
		for _, fix := range chosen {
			scripts = append(scripts, fix.script)
		}
		fmt.Fprintln(out, "\nMaking the changes. "+adminNote)
		err = runAsAdmin(ctx, scripts)
	}
	fmt.Fprint(out, "Checking again.\n\n")
	after := (&results{out: out, quiet: true}).run(ctx, securityChecks)
	fixed := fixedNames(found, after)
	problems := 0
	for _, f := range found {
		if f.Status == warn || f.Status == bad {
			problems++
		}
	}
	for _, f := range after {
		// Only what this was about, which can be part of the problems.
		asked := slices.ContainsFunc(found, func(old finding) bool { return old.Name == f.Name })
		if asked && (slices.Contains(fixed, f.Name) || f.Status == warn || f.Status == bad) {
			f.Advice = ""
			printFindings(out, []finding{f})
		}
	}
	fmt.Fprintf(out, "\nFixed %d of %d.\n", len(fixed), problems)
	// Believe the second look over what the commands said.
	if err == nil && len(fixed) == 0 && len(chosen) > 0 {
		err = errors.New("the changes didn't take. This computer may be managed by a company or school")
	}
	return fixed, after, err
}

// fixedNames lists the problems that are gone, including ones with nothing left to show.
func fixedNames(before, after []finding) []string {
	var fixed []string
	for _, f := range before {
		if f.Status != warn && f.Status != bad {
			continue
		}
		i := slices.IndexFunc(after, func(a finding) bool { return a.Name == f.Name })
		if i < 0 || after[i].Status == good {
			fixed = append(fixed, f.Name)
		}
	}
	return fixed
}

// overRemote says whether this very session comes in over the remote access that a
// fix would turn off.
func overRemote() bool {
	return os.Getenv("SSH_CONNECTION") != "" || strings.HasPrefix(os.Getenv("SESSIONNAME"), "RDP-")
}
