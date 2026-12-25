package cmd

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// findCrashes reads the start of each report that macOS wrote since the given time.
func findCrashes(ctx context.Context, since time.Time) ([]crash, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var found []crash
	for _, dir := range []string{filepath.Join(home, "Library/Logs/DiagnosticReports"), "/Library/Logs/DiagnosticReports"} {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			// Accounts that aren't administrators can't read the shared folder.
			if err != nil || !entry.Type().IsRegular() {
				return ctx.Err()
			}
			info, err := entry.Info()
			if err != nil || info.ModTime().Before(since) {
				return nil
			}
			file, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer file.Close()
			if c, ok := readCrash(entry.Name(), file); ok && c.when.After(since) {
				found = append(found, c)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}

// readCrash understands the .ips files, which start with a line of JSON, and the older
// kind that starts with lines such as "Command: Safari".
func readCrash(name string, report io.Reader) (crash, bool) {
	lines := bufio.NewScanner(io.LimitReader(report, 64<<10))
	lines.Buffer(nil, 64<<10)
	if filepath.Ext(name) == ".ips" {
		var head struct {
			Type     string `json:"bug_type"`
			App      string `json:"app_name"`
			Name     string `json:"name"`
			Time     string `json:"timestamp"`
			Platform int    `json:"platform"`
			Apple    int    `json:"is_first_party"`
		}
		if !lines.Scan() || json.Unmarshal(lines.Bytes(), &head) != nil || head.Platform > 1 {
			return crash{}, false // apps in the iPhone simulator aren't part of this Mac
		}
		when, err := time.Parse("2006-01-02 15:04:05.00 -0700", head.Time)
		if err != nil {
			return crash{}, false
		}
		c := crash{app: appName(cmp.Or(head.App, head.Name)), when: when, system: head.Apple == 1}
		switch head.Type {
		case "309", "109":
		case "210":
			c.app, c.whole, c.system = "This Mac", true, false
		case "288":
			c.froze = true
		default: // running low on memory, statistics and so on
			return crash{}, false
		}
		return c, c.app != ""
	}
	c := crash{froze: filepath.Ext(name) == ".hang" || filepath.Ext(name) == ".spin"}
	for n := 0; n < 60 && lines.Scan(); n++ {
		key, value, _ := strings.Cut(lines.Text(), ":")
		value = strings.TrimSpace(value)
		switch key {
		case "Date/Time":
			c.when, _ = time.Parse("2006-01-02 15:04:05.000 -0700", value)
		case "Command":
			c.app = appName(value)
		case "Event":
			c.froze = c.froze || value == "hang"
		}
	}
	// The rest are about using a lot of power or disk, which isn't a crash.
	return c, c.froze && c.app != "" && !c.when.IsZero()
}
