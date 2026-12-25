package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// The first run on a Mac waits for the person to answer a permission question.
const startupTimeout = 2 * time.Minute

// startupItem is something that opens or runs when the person logs in.
type startupItem struct {
	name   string
	id     string // tells apart items with the same name
	detail string
	on     bool
	set    func(ctx context.Context, on bool) error
}

func init() {
	startup := &cobra.Command{
		Use:   "startup",
		Short: "List what opens at startup, and turn items on or off",
		Long: "List what opens when you log in. Fewer items means a faster start.\n\n" +
			"Turning an item off doesn't delete the app or close it now, and you can turn it\n" +
			"back on. On a Mac, your terminal may ask for permission to control System Events,\n" +
			"which keeps the list of login items.",
		Example: "  sef startup\n  sef startup off spotify\n  sef startup on spotify",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), startupTimeout)
			defer cancel()
			items, err := startupItems(ctx)
			// Part of the list is still worth showing.
			if len(items) > 0 || err == nil {
				printStartup(cmd.OutOrStdout(), items)
			}
			return err
		},
	}
	for _, on := range []bool{false, true} {
		word := onOff(on)
		startup.AddCommand(&cobra.Command{
			Use:   word + " <name>",
			Short: "Turn " + word + " something that opens at startup",
			Args:  cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				ctx, cancel := context.WithTimeout(cmd.Context(), startupTimeout)
				defer cancel()
				return switchStartup(ctx, cmd.OutOrStdout(), strings.Join(args, " "), on)
			},
		})
	}
	rootCmd.AddCommand(startup)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func byName(items []startupItem) {
	slices.SortStableFunc(items, func(a, b startupItem) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
}

func nameWidth(items []startupItem) int {
	width := 0
	for _, item := range items {
		width = max(width, len([]rune(item.name)))
	}
	return width
}

func printStartup(out io.Writer, items []startupItem) {
	byName(items)
	width := nameWidth(items)
	for _, on := range []bool{true, false} {
		title := "Opens at startup"
		if !on {
			title = "Turned off"
		}
		for _, item := range items {
			if item.on != on {
				continue
			}
			if title != "" {
				fmt.Fprintln(out, title)
				title = ""
			}
			fmt.Fprintf(out, "  %-*s  %s\n", width, item.name, item.detail)
		}
		if title == "" {
			fmt.Fprintln(out)
		}
	}
	if len(items) == 0 {
		fmt.Fprint(out, "Nothing opens at startup.\n\n")
	} else {
		fmt.Fprintln(out, "To turn one off: sef startup off <name>")
	}
	if startupNote != "" {
		fmt.Fprintln(out, startupNote)
	}
}

func switchStartup(ctx context.Context, out io.Writer, name string, on bool) error {
	items, listErr := startupItems(ctx)
	item, err := findStartup(items, name)
	if errors.Is(err, errNoStartupItem) {
		if listErr != nil {
			return listErr // it may be in the part that couldn't be read
		}
		if on {
			// A Mac forgets login items that are off, so look for the app itself.
			if app, found := startupApp(name); found {
				item, err = app, nil
			}
		}
	}
	if err != nil {
		return err
	}
	if item.on == on {
		fmt.Fprintf(out, "%s is already %s.\n", item.name, onOff(on))
		return nil
	}
	if items, err = flipStartup(ctx, item, on); err != nil {
		return err
	}
	if on {
		fmt.Fprintf(out, "%s will open at startup.\n", item.name)
		return nil
	}
	again := item.name
	if _, err := findStartup(items, again); err != nil {
		again = item.id // the name alone isn't enough to find it again
	}
	fmt.Fprintf(out, "%s won't open at startup anymore.\nTo undo: sef startup on %s\n", item.name, quoted(again))
	return nil
}

// flipStartup turns an item on or off and returns the new list. It checks that it
// worked instead of trusting the system's answer.
func flipStartup(ctx context.Context, item startupItem, on bool) ([]startupItem, error) {
	if err := item.set(ctx, on); err != nil {
		return nil, err
	}
	items, err := startupItems(ctx)
	if err != nil {
		return nil, err
	}
	now := slices.ContainsFunc(items, func(i startupItem) bool { return i.id == item.id && i.on })
	if now != on {
		return nil, fmt.Errorf("%s didn't turn %s. Try it in %s", item.name, onOff(on), startupSettings)
	}
	return items, nil
}

var errNoStartupItem = errors.New("nothing at startup has that name")

// findStartup picks the item with this name or ID, or the only one containing it.
func findStartup(items []startupItem, name string) (startupItem, error) {
	var exact, partial []startupItem
	for _, item := range items {
		if strings.EqualFold(item.name, name) || strings.EqualFold(item.id, name) {
			exact = append(exact, item)
		}
		if strings.Contains(strings.ToLower(item.name), strings.ToLower(name)) {
			partial = append(partial, item)
		}
	}
	found := exact
	if len(found) == 0 {
		found = partial
	}
	switch len(found) {
	case 0:
		return startupItem{}, fmt.Errorf("%w: %s. See the list with: sef startup", errNoStartupItem, name)
	case 1:
		return found[0], nil
	}
	var choices []string
	for _, item := range found {
		choices = append(choices, fmt.Sprintf("  %s: %s", item.name, quoted(item.id)))
	}
	return startupItem{}, fmt.Errorf("%q matches more than one item. Use one of the longer names after the colon:\n%s", name, strings.Join(choices, "\n"))
}

func quoted(text string) string {
	if strings.ContainsAny(text, " ()&'") || runtime.GOOS == "windows" && strings.ContainsAny(text, ",;{}") {
		return `"` + text + `"`
	}
	return text
}
