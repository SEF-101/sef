package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
	"rsc.io/qr"
)

func init() {
	var file, wifi string
	cmd := &cobra.Command{
		Use:   "qr [link or text]",
		Short: "Make a QR code for a link, some text or Wi-Fi",
		Long: "Show a QR code that any phone camera can scan, or save it as a picture with --out.\n\n" +
			"With --wifi, it asks for the password and makes a code that joins the network. Anyone\n" +
			"who scans that code can read the password. Codes are made on this computer and don't\n" +
			"go through any website, so they never stop working.",
		Example: "  sef qr example.com\n  sef qr https://example.com --out code.png\n  sef qr --wifi \"Pat's House\" --out wifi.png",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			text, about := "", ""
			switch {
			case wifi != "" && len(args) > 0:
				return errors.New("--wifi makes its own code, so don't add a link or text")
			case wifi != "":
				fmt.Fprintf(out, "Password for %s (press Enter if it has none): ", wifi)
				password, err := readSecret(cmd)
				if err != nil {
					return err
				}
				text, about = wifiCode(wifi, password), "Joins the Wi-Fi network "+wifi
			case len(args) == 0:
				return errors.New("say what it should open, such as: sef qr example.com")
			default:
				if text = strings.Join(args, " "); isBareLink(text) {
					text = "https://" + text
				}
				about = "Says " + text
				if strings.Contains(text, "://") && !strings.Contains(text, " ") {
					about = "Opens " + text
				}
			}
			if file != "" && !strings.EqualFold(filepath.Ext(file), ".png") {
				return errors.New("sef saves QR codes as PNG pictures, so the name has to end in .png")
			}
			code, err := qr.Encode(text, qr.M)
			if err != nil {
				return errors.New("that's too much for one QR code. Try something shorter, such as a link to it")
			}
			if file != "" {
				code.Scale = max(8, 1000/(code.Size+8)) // sharp enough to print
				if err := saveNew(file, string(code.PNG())); err != nil {
					return err
				}
				fmt.Fprintf(out, "%s\nSaved %s\n", about, file)
				return nil
			}
			color := ui.NewPainter(os.Stdout).Text("#000000", "x") != "x"
			fmt.Fprintf(out, "\n%s\n%s\n", drawQR(code, color), about)
			return nil
		},
	}
	cmd.Flags().StringVarP(&file, "out", "o", "", "save the code to this PNG file instead of showing it")
	cmd.Flags().StringVarP(&wifi, "wifi", "w", "", "make a code that joins the Wi-Fi network with this name")
	rootCmd.AddCommand(cmd)
}

// readSecret doesn't show what's typed.
func readSecret(cmd *cobra.Command) (string, error) {
	if cmd.InOrStdin() == os.Stdin && term.IsTerminal(os.Stdin.Fd()) {
		typed, err := term.ReadPassword(os.Stdin.Fd())
		fmt.Fprintln(cmd.OutOrStdout())
		return string(typed), err
	}
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	fmt.Fprintln(cmd.OutOrStdout())
	if err != nil && line == "" {
		return "", errors.New("no password was given")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// isBareLink spots a web address without the https:// that phones need to see.
func isBareLink(text string) bool {
	return regexp.MustCompile(`^(?i)([a-z0-9-]+\.)+[a-z]{2,}(:\d+)?([/?#]\S*)?$`).MatchString(text)
}

func wifiCode(name, password string) string {
	safe := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	if password == "" {
		return "WIFI:T:nopass;S:" + safe.Replace(name) + ";;"
	}
	return "WIFI:T:WPA;S:" + safe.Replace(name) + ";P:" + safe.Replace(password) + ";;"
}

// drawQR fits two rows of the code in each line. Cameras need dark on light with a wide
// edge around it, whatever colors the terminal has.
func drawQR(code *qr.Code, color bool) string {
	const edge = 4
	var b strings.Builder
	for y := -edge; y < code.Size+edge; y += 2 {
		if color {
			b.WriteString("\x1b[38;5;16;48;5;231m")
		}
		for x := -edge; x < code.Size+edge; x++ {
			top, bottom := code.Black(x, y), code.Black(x, y+1)
			switch {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		if color {
			b.WriteString("\x1b[0m")
		}
		b.WriteByte('\n')
	}
	return b.String()
}
