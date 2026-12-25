package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"
)

type status int

const (
	good    status = iota
	warn           // worth fixing soon
	bad            // needs fixing now
	info           // a fact, neither good nor bad
	unknown        // could not be checked
)

// finding is one line of a checkup: what was looked at and how it is doing.
type finding struct {
	Name   string
	Value  string
	Status status
	Advice string
	// Run is a sef command that helps. It is shown in the terminal but not in reports.
	Run string
	// Private findings, such as IP addresses, are left out of reports.
	Private bool
}

// check is a group of findings that are gathered together.
type check struct {
	name string
	run  func(context.Context) ([]finding, error)
}

// runChecks runs every check at once and hands each result to show in order.
func runChecks(ctx context.Context, checks []check, show func([]finding)) []finding {
	results := make([]chan []finding, len(checks))
	for i, c := range checks {
		results[i] = make(chan []finding, 1)
		go func() {
			found, err := c.run(ctx)
			if err != nil {
				found = []finding{{Name: c.name, Value: "Couldn't check this", Status: unknown}}
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					found[0].Value = "Took too long to check. Try again later"
				}
			}
			results[i] <- found
		}()
	}
	var all []finding
	for _, result := range results {
		found := <-result
		show(found)
		all = append(all, found...)
	}
	return all
}

// printFindings writes findings as aligned rows with advice underneath.
func printFindings(out io.Writer, findings []finding) {
	for _, f := range findings {
		printFinding(out, "", f)
	}
}

// printFinding writes one row, with room in front for a number.
func printFinding(out io.Writer, number string, f finding) {
	mark := map[status]string{good: "✓", warn: "!", bad: "✗", info: "·", unknown: "?"}[f.Status]
	if number != "" {
		number += " "
	}
	indent := strings.Repeat(" ", len(number))
	pad := strings.Repeat(" ", max(1, 16-utf8.RuneCountInString(f.Name)))
	fmt.Fprintf(out, "  %s%s %s%s%s\n", number, mark, f.Name, pad, f.Value)
	if f.Advice != "" {
		fmt.Fprintf(out, "    %s→ %s\n", indent, f.Advice)
	}
	if f.Run != "" {
		fmt.Fprintf(out, "    %s→ Try: %s\n", indent, f.Run)
	}
}

// summary says in one line how many findings need attention.
func summary(findings []finding) string {
	count, unchecked := 0, 0
	for _, f := range findings {
		switch f.Status {
		case warn, bad:
			count++
		case unknown:
			unchecked++
		}
	}
	text := "Everything looks good."
	switch {
	case count == 1:
		text = "1 thing needs attention."
	case count > 1:
		text = fmt.Sprintf("%d things need attention.", count)
	case unchecked > 0:
		text = "No problems found."
	}
	if unchecked == 1 {
		text += " 1 check couldn't run."
	} else if unchecked > 1 {
		text += fmt.Sprintf(" %d checks couldn't run.", unchecked)
	}
	return text
}

// output runs a program and returns what it printed.
func output(ctx context.Context, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	var stdout bytes.Buffer
	c.Stdout = &stdout
	err := c.Run()
	return strings.TrimSpace(stdout.String()), err
}

// checksNamed picks some of the checkup's checks.
func checksNamed(names ...string) []check {
	var picked []check
	for _, c := range checkupChecks {
		if slices.Contains(names, c.name) {
			picked = append(picked, c)
		}
	}
	return picked
}
