package cmd

import (
	"bufio"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestResultsShowWhatMatters(t *testing.T) {
	checks := []check{{"Test", func(context.Context) ([]finding, error) {
		return []finding{{Name: "Disk", Status: bad, Run: "sef space"}, {Name: "Memory"}, {Name: "Startup"}, {Name: "Computer", Status: info},
			{Name: "Last restart", Status: warn, Advice: "Restart it."}, {Name: "Broken", Status: unknown}}, nil
	}}}

	var out strings.Builder
	r := &results{out: &out, number: true}
	found := r.run(t.Context(), checks)
	mustContain(t, out.String(), " 1. ✗ Disk", "     ! Last restart", "? Broken")
	mustNotContain(t, out.String(), "Memory", "Computer", "sef space", " 2.", "Checking")
	if len(r.helpful) != 1 || r.helpful[0].Run != "sef space" {
		t.Errorf("can help with %+v", r.helpful)
	}
	if got := r.conclusion(found); got != "2 things need attention. 1 check couldn't run. 2 others look good." {
		t.Error(got)
	}

	out.Reset()
	(&results{out: &out, all: true}).run(t.Context(), checks)
	mustContain(t, out.String(), "  ✓ Memory", "  · Computer", "  ✗ Disk", "Try: sef space")
}

func TestOfferFixes(t *testing.T) {
	ran := ""
	fake := &cobra.Command{Use: "pretend", RunE: func(cmd *cobra.Command, args []string) error {
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		ran += strings.TrimSpace(line)
		return nil
	}}
	rootCmd.AddCommand(fake)
	defer rootCmd.RemoveCommand(fake)
	problems := []finding{{Name: "One", Status: warn, Run: "sef pretend"}, {Name: "Two", Status: warn, Run: "sef pretend"}}
	offer := func(answers string) string {
		ran = ""
		var out strings.Builder
		offerFixes(&cobra.Command{}, bufio.NewReader(strings.NewReader(answers)), &out, problems)
		return out.String()
	}
	if offer(""); ran != "" {
		t.Error("did something without an answer")
	}
	// The answer to the command's own question must reach it.
	if text := offer("9\n2\nyes\n\n"); ran != "yes" || !strings.Contains(text, "isn't a number from 1 to 2") || !strings.Contains(text, "Any others?") {
		t.Errorf("ran %q\n%s", ran, text)
	}
	if text := offer("1 2\na\nb\n"); ran != "ab" || strings.Contains(text, "Any others?") {
		t.Errorf("ran %q\n%s", ran, text)
	}
}

func TestIdleAppsAreLeftOut(t *testing.T) {
	if got := judgeProcesses([]process{{"Browser", 0.4, 5}}); got[0].Value != "Nothing much" {
		t.Errorf("got %+v", got[0])
	}
}

func TestSlowUpdatesDontHoldUpTheRest(t *testing.T) {
	answer := func(name string) check {
		return check{name, func(context.Context) ([]finding, error) { return []finding{{Name: name, Status: warn}}, nil }}
	}
	shown := make(chan struct{})
	updates := check{slowCheck, func(ctx context.Context) ([]finding, error) {
		select {
		case <-shown: // security is on the screen
		case <-ctx.Done():
			t.Error("security waited for the updates")
		}
		return []finding{{Name: slowCheck, Status: warn}}, nil
	}}
	out := &signalWriter{want: "Firewall", seen: shown}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	r := &results{out: out, number: true}
	groups := checkBoth(ctx, r, []check{answer("Disk"), updates}, []check{answer("Firewall")})
	disk, firewall, last := strings.Index(out.text, "Disk"), strings.Index(out.text, "Firewall"), strings.Index(out.text, slowCheck)
	if disk < 0 || disk > firewall || firewall > last {
		t.Errorf("wrong order:\n%s", out.text)
	}
	// On the page it stays with the rest of the computer.
	if rows := groups[0].Rows; len(rows) != 2 || rows[1].Name != slowCheck || len(groups[1].Rows) != 1 {
		t.Errorf("got %+v", groups)
	}
	if len(checksNamed(slowCheck)) != 1 {
		t.Errorf("no check is called %s", slowCheck)
	}
}

// signalWriter closes seen once want has been written.
type signalWriter struct {
	text, want string
	seen       chan struct{}
}

func (w *signalWriter) Write(p []byte) (int, error) {
	before := strings.Contains(w.text, w.want)
	w.text += string(p)
	if !before && strings.Contains(w.text, w.want) {
		close(w.seen)
	}
	return len(p), nil
}
