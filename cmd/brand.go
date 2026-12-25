package cmd

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

// The wordmark is Anton turned into outlines, so it needs no font installed.
//
//go:embed wordmark.svg
var wordmarkSVG string

// wordmarkText is the same wordmark for terminals. The installers draw it too.
//
//go:embed wordmark.txt
var wordmarkText string

const (
	brandBlue   = "#5F98E7"
	taglineGray = "#7C7C88"
	fontsURL    = "https://fonts.googleapis.com/css2?family=Anton&family=Lato:wght@300;400;700&display=swap"
)

type brandColor struct{ name, hex, use string }

// brandColors are the main colors in the SEF design system. blue is brand-blue there.
var brandColors = []brandColor{
	{"blue", brandBlue, "The SEF wordmark, always. Also prices"},
	{"blue-deep", "#013781", "Outer glow of the wordmark"},
	{"primary", "#3B82F6", "Page titles, focus and hover"},
	{"primary-strong", "#2563EB", "Main buttons"},
	{"link", "#93C5FD", "Links on dark"},
	{"ink", "#000000", "Hero background"},
	{"bg-page", "#0B0B0E", "Page background"},
	{"surface", "#111118", "Raised elements"},
	{"border", "#1E1E2A", "Hairlines"},
	{"text-strong", "#FFFFFF", "Headings, never the wordmark"},
	{"text-body", "#A1A1AA", "Body text"},
	{"tagline-gray", taglineGray, "The tagline under the wordmark"},
	{"success", "#22C55E", "Success"},
	{"danger", "#EF4444", "Errors"},
}

func init() {
	var file string

	names := []string{"logo", "fonts"}
	for _, c := range brandColors {
		names = append(names, c.name)
	}
	brand := &cobra.Command{
		Use:   "brand [color | fonts | logo]",
		Short: "Show the SEF colors, fonts and logo, or copy one",
		Long: "Show the SEF colors, fonts and logo. Name one to copy it.\n\n" +
			"fonts copies the Google Fonts link. logo copies the wordmark as SVG code, or saves\n" +
			"it as a file with --out.",
		Example:   "  sef brand blue\n  sef brand logo --out sef.svg",
		ValidArgs: names,
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file != "" && (len(args) == 0 || args[0] != "logo") {
				return errors.New("--out only works with: sef brand logo")
			}
			paint := ui.NewPainter(os.Stdout)
			out := cmd.OutOrStdout()
			if len(args) == 0 {
				fmt.Fprint(out, brandSheet(paint))
				return nil
			}
			switch args[0] {
			case "logo":
				if file != "" {
					if err := saveNew(file, wordmarkSVG); err != nil {
						return err
					}
					fmt.Fprintln(out, "Saved", file)
					return nil
				}
				if err := ui.Copy(wordmarkSVG); err != nil {
					return err
				}
				fmt.Fprintln(out, "Copied the logo as SVG code")
			case "fonts":
				if err := ui.Copy(fontsURL); err != nil {
					return err
				}
				fmt.Fprintln(out, "Copied", fontsURL)
			default:
				for _, c := range brandColors {
					if c.name != args[0] {
						continue
					}
					if err := ui.Copy(c.hex); err != nil {
						return err
					}
					fmt.Fprintf(out, "%sCopied %s\n", paint.Swatch(c.hex), c.hex)
				}
			}
			return nil
		},
	}
	brand.Flags().StringVarP(&file, "out", "o", "", "save the logo to this file instead of copying it")
	rootCmd.AddCommand(brand)
}

// brandSheet is everything at a glance.
func brandSheet(paint ui.Painter) string {
	var sheet strings.Builder
	sheet.WriteString("\n")
	for _, line := range strings.Split(strings.TrimRight(wordmarkText, "\n"), "\n") {
		sheet.WriteString(paint.Text(brandBlue, line) + "\n")
	}
	sheet.WriteString("\n")
	for _, word := range []string{"SOFTWARE & ", "ELECTRONICS ", "FIRM"} {
		sheet.WriteString(paint.Text(brandBlue, word[:1]) + paint.Text(taglineGray, word[1:]))
	}
	sheet.WriteString("\n\nColors\n")
	for _, c := range brandColors {
		fmt.Fprintf(&sheet, "  %s%-15s %s  %s\n", paint.Swatch(c.hex), c.name, c.hex, c.use)
	}
	sheet.WriteString("\nFonts\n" +
		"  Anton  The wordmark, headlines and prices\n" +
		"  Lato   Everything people read\n" +
		"\nCopy one with: sef brand blue, sef brand fonts, or sef brand logo\n")
	return sheet.String()
}

// wordmarkPath is just the outline from the logo, for pages that style it themselves.
func wordmarkPath() string {
	_, rest, _ := strings.Cut(wordmarkSVG, ` d="`)
	path, _, _ := strings.Cut(rest, `"`)
	return path
}

// saveNew writes a file but never replaces one.
func saveNew(path, text string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(text)
	return errors.Join(err, file.Close())
}
