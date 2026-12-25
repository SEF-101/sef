package cmd

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	var page, copied, noOpen bool
	var client, file string

	specs := &cobra.Command{
		Use:   "specs",
		Short: "Show this computer's model, serial number and parts",
		Long: "Show the model, serial number, processor, memory, storage, screens and where to check\n" +
			"the warranty. Use --page to save it as a SEF-branded page for a quote or an inventory.\n\n" +
			"The serial number identifies this computer, so don't post it in public.",
		Example: "  sef specs\n  sef specs --copy\n  sef specs --client \"Pat Lee\"",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(specsChecks) == 0 {
				return fmt.Errorf("specs does not work on %s yet", runtime.GOOS)
			}
			out := cmd.OutOrStdout()
			found := checkFor(cmd.Context(), specsChecks, func(f []finding) { printFindings(out, f) })
			if !slices.ContainsFunc(found, func(f finding) bool { return f.Status != unknown }) {
				return errors.New("couldn't read anything about this computer")
			}
			if copied {
				if err := ui.Copy(plainSpecs(found)); err != nil {
					return err
				}
				fmt.Fprintln(out, "\nCopied")
			}
			if !page && client == "" && file == "" {
				return nil
			}
			data := newReport(client, time.Now(), []reportGroup{{"This computer", found}})
			data.Title, data.Summary = "Computer specs", ""
			path, err := saveReport(file, data)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "\nSaved %s\n", path)
			if noOpen {
				return nil
			}
			return openFile(path)
		},
	}
	specs.Flags().BoolVar(&copied, "copy", false, "copy them as text")
	specs.Flags().BoolVarP(&page, "page", "p", false, "save them as a page")
	specs.Flags().StringVarP(&client, "client", "c", "", "name to put on the page")
	specs.Flags().StringVarP(&file, "out", "o", "", "where to save the page (default: a dated file in this folder)")
	specs.Flags().BoolVar(&noOpen, "no-open", false, "save the page without opening it")
	rootCmd.AddCommand(specs)
}

// plainSpecs is one line per fact. The clipboard only takes plain letters.
func plainSpecs(found []finding) string {
	var b strings.Builder
	for _, f := range found {
		if f.Status != unknown {
			fmt.Fprintf(&b, "%s: %s\n", f.Name, f.Value)
		}
	}
	return strings.Map(func(r rune) rune {
		if r > 126 {
			return -1 // such as the ® in processor names
		}
		return r
	}, b.String())
}

// specRows turns names and values into rows, leaving out what the computer didn't say.
func specRows(pairs ...string) []finding {
	var rows []finding
	for i := 0; i+1 < len(pairs); i += 2 {
		if value := strings.TrimSpace(pairs[i+1]); value != "" {
			rows = append(rows, finding{Name: pairs[i], Value: value, Status: info})
		}
	}
	return rows
}

func specBattery(ctx context.Context) ([]finding, error) {
	found, err := checkBattery(ctx)
	for i := range found {
		found[i] = finding{Name: "Battery", Value: found[i].Value, Status: info}
	}
	return found, err
}

// realValue drops what makers leave in when they don't fill a number in.
func realValue(text string) string {
	text = strings.TrimSpace(text)
	for _, filler := range []string{"o.e.m", "default string", "system serial", "none", "not specified", "invalid", "sku"} {
		if strings.Contains(strings.ToLower(text), filler) {
			return ""
		}
	}
	if strings.Trim(text, "0") == "" {
		return ""
	}
	return text
}

func warrantyPage(maker string) string {
	for name, page := range map[string]string{
		"dell": "https://www.dell.com/support/home", "alienware": "https://www.dell.com/support/home",
		"lenovo": "https://pcsupport.lenovo.com/warranty-lookup",
		"hp":     "https://support.hp.com/check-warranty", "hewlett": "https://support.hp.com/check-warranty",
		"asus": "https://www.asus.com/support/warranty-status-inquiry",
	} {
		if strings.HasPrefix(strings.ToLower(maker), name) {
			return page
		}
	}
	return ""
}
