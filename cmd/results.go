package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

// results shows findings as they come in. Unless all is set, it only shows what needs
// attention and counts the rest.
type results struct {
	out io.Writer
	all bool
	// quiet shows nothing but what's being checked.
	quiet bool
	// number gives each problem that sef can help with a number to pick it by.
	number  bool
	helpful []finding // the numbered ones, in order

	waiting []string // checks that haven't answered yet
	drawn   int      // how long the waiting line on the screen is
}

// run does the checks and shows what they find.
func (r *results) run(ctx context.Context, checks []check) []finding {
	r.waiting = nil
	for _, c := range checks {
		r.waiting = append(r.waiting, c.name)
	}
	r.wait()
	found := checkFor(ctx, checks, r.show)
	r.clear()
	return found
}

func (r *results) show(found []finding) {
	r.clear()
	for _, f := range found {
		if r.quiet || !r.all && (f.Status == good || f.Status == info) {
			continue
		}
		mark := ""
		if r.number {
			mark = "   "
			if canHelp(f) {
				r.helpful = append(r.helpful, f)
				mark = fmt.Sprintf("%2d.", len(r.helpful))
				f.Run = "" // picking the number does the same
			}
		}
		printFinding(r.out, mark, f)
	}
	if len(r.waiting) > 0 {
		r.waiting = r.waiting[1:]
	}
	r.wait()
}

// wait says what is taking so long, since nothing else shows when all is well.
func (r *results) wait() {
	if file, ok := r.out.(*os.File); !ok || len(r.waiting) == 0 || !term.IsTerminal(file.Fd()) {
		return
	}
	text := "  Checking: " + r.waiting[0]
	fmt.Fprint(r.out, "\r"+text)
	r.drawn = utf8.RuneCountInString(text)
}

func (r *results) clear() {
	if r.drawn > 0 {
		fmt.Fprint(r.out, "\r"+strings.Repeat(" ", r.drawn)+"\r")
		r.drawn = 0
	}
}

// conclusion is the summary, with how much of what was left out is fine.
func (r *results) conclusion(found []finding) string {
	text := summary(found)
	fine, problems := 0, 0
	for _, f := range found {
		switch f.Status {
		case good:
			fine++
		case warn, bad:
			problems++
		}
	}
	if !r.all && problems > 0 && fine > 0 {
		text += fmt.Sprintf(" %d %s good.", fine, map[bool]string{true: "other looks", false: "others look"}[fine == 1])
	}
	return text
}
