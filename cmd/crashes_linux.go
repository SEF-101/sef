package cmd

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// findCrashes asks systemd, which keeps every crash where it's set up to. Ubuntu instead
// leaves one report for each program.
func findCrashes(ctx context.Context, since time.Time) ([]crash, error) {
	var found []crash
	if _, err := exec.LookPath("coredumpctl"); err == nil {
		// It exits with an error when there are none.
		text, _ := output(ctx, "coredumpctl", "list", "--json=short", "--no-pager")
		found = append(found, parseCoredumps(text, since)...)
	}
	reports, err := filepath.Glob("/var/crash/*.crash")
	if err != nil {
		return nil, err
	}
	for _, file := range reports {
		if info, err := os.Stat(file); err == nil && info.ModTime().After(since) {
			if c, ok := crashFromReport(filepath.Base(file), info.ModTime()); ok {
				found = append(found, c)
			}
		}
	}
	return found, ctx.Err()
}

func parseCoredumps(text string, since time.Time) []crash {
	var dumps []struct {
		Time int64
		Exe  string
	}
	if json.Unmarshal([]byte(text), &dumps) != nil {
		return nil
	}
	var found []crash
	for _, d := range dumps {
		if when := time.UnixMicro(d.Time); when.After(since) && d.Exe != "" {
			found = append(found, crashOf(d.Exe, when))
		}
	}
	return found
}

// crashFromReport reads names such as _usr_bin_gedit.1000.crash, because the report
// itself may belong to someone else.
func crashFromReport(name string, when time.Time) (crash, bool) {
	program, _, _ := strings.Cut(strings.TrimPrefix(name, "_"), ".")
	if program == "" {
		return crash{}, false
	}
	return crashOf("/"+strings.ReplaceAll(program, "_", "/"), when), true
}

func crashOf(program string, when time.Time) crash {
	// Apps are in /usr/bin, and the parts that work unseen are in folders like these.
	system := strings.Contains(program, "/libexec/") || strings.Contains(program, "/sbin/") || strings.HasPrefix(program, "/usr/lib/")
	return crash{app: filepath.Base(program), when: when, system: system}
}
