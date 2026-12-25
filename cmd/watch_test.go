package cmd

import (
	"strings"
	"testing"
	"time"
)

func TestWatcher(t *testing.T) {
	now := time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)
	w := &watcher{start: now, apps: func(byMemory bool) []string {
		if byMemory {
			return []string{"Browser"}
		}
		return []string{"Game", "Browser"}
	}, blame: func() string { return "Blame the router." }}
	var text strings.Builder
	see := func(looks int, cpu, memory float64, online bool) {
		for range looks {
			now = now.Add(5 * time.Second)
			for _, line := range w.note(look{now, cpu, memory, online}) {
				text.WriteString(line + "\n")
			}
		}
	}
	see(3, 10, 50, true)
	see(1, 99, 50, false) // a hiccup
	see(3, 10, 50, true)
	if text.Len() > 0 {
		t.Errorf("noted a hiccup:\n%s", text.String())
	}
	see(12, 10, 50, false)
	see(3, 10, 50, true)
	see(6, 95, 97, true)
	see(4, 80, 50, true) // still busy, not calm yet
	see(3, 10, 50, true)
	now = now.Add(2 * time.Hour)
	see(3, 10, 50, true)
	see(2, 10, 50, false) // still going at the end
	mustContain(t, text.String(), "The internet dropped. Blame the router.", "came back after 1 minute.", "The processor is full. Using the most: Game, Browser.",
		"The memory is almost full. Using the most: Browser.", "calmed down after", "asleep for 2 hours")
	if n := strings.Count(text.String(), "\n"); n != 8 {
		t.Errorf("%d notes:\n%s", n, text.String())
	}
	got := w.summary(now)
	mustContain(t, got, "Watched for 3 minutes", "dropped 2 times", "Blame the router.", "processor was full once", "mostly because of Game", "memory was almost full once")

	quiet := &watcher{start: now}
	mustContain(t, quiet.summary(now.Add(90*time.Minute)), "Watched for 1 hour 30 minutes.", "never full")
}

func TestParseWait(t *testing.T) {
	for text, want := range map[string]time.Duration{"2h": 2 * time.Hour, "45": 45 * time.Minute, "1h30m": 90 * time.Minute, "1.5 hours": 90 * time.Minute,
		"10 min": 10 * time.Minute, "1 hour 5 minutes": 65 * time.Minute, "30 seconds": 30 * time.Second} {
		if got, err := parseWait(text); err != nil || got != want {
			t.Errorf("%s: got %v, %v", text, got, err)
		}
	}
	for _, text := range []string{"soon", "", "-5", "0", "1000h", "2x"} {
		if _, err := parseWait(text); err == nil {
			t.Errorf("%q should be refused", text)
		}
	}
}
