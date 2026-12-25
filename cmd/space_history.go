package cmd

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
)

const (
	// smallestGrowth is how much bigger something must be to get mentioned.
	smallestGrowth = 100_000_000
	// Sizes are compared with a scan this old or older once there is one, so
	// running it twice in a row doesn't hide what grew.
	historyAge = 7 * 24 * time.Hour
)

// spaceRecord is an earlier scan. It stays on this computer.
type spaceRecord struct {
	When       time.Time        `json:"when"`
	Unreadable int              `json:"unreadable"`
	Sizes      map[string]int64 `json:"sizes"`
}

// historyPath is next to the settings.
func historyPath() (string, error) {
	settings, err := config.Path()
	return filepath.Join(filepath.Dir(settings), "space.json"), err
}

// compareSpace shows what grew since an earlier scan, and saves this one if there
// was none or it is getting old.
func compareSpace(out io.Writer, path string, items []spaceItem, unreadable int, home string, now time.Time) error {
	var before spaceRecord
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &before)
	}
	if err == nil {
		// Being allowed into more folders than last time looks like growth but isn't.
		if unreadable >= before.Unreadable/2 {
			printGrowth(out, growth(before.Sizes, items), before.When, home)
		}
		if now.Sub(before.When) < historyAge {
			return nil
		}
	} else {
		fmt.Fprintln(out, "\nNext time, this also shows what grew since today.")
	}

	record := spaceRecord{now, unreadable, map[string]int64{}}
	for _, item := range items {
		record.Sizes[item.path] = item.size
		for _, i := range item.inside {
			if i.size >= smallestFile {
				record.Sizes[i.path] = i.size
			}
		}
	}
	if data, err = json.Marshal(record); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// growth lists what got bigger, by how much, most first.
func growth(before map[string]int64, items []spaceItem) []spaceItem {
	var grew []spaceItem
	for _, item := range items {
		more := spaceItem{path: item.path, size: item.size - before[item.path]}
		if more.size < smallestGrowth {
			continue
		}
		// Name the folder inside when nearly all of it happened there.
		for _, i := range item.inside {
			if d := i.size - before[i.path]; d >= more.size/10*8 {
				more = spaceItem{path: i.path, size: d}
				break
			}
		}
		grew = append(grew, more)
	}
	slices.SortFunc(grew, func(a, b spaceItem) int { return cmp.Compare(b.size, a.size) })
	return grew
}

func printGrowth(out io.Writer, grew []spaceItem, since time.Time, home string) {
	day := since.Local().Format("January 2")
	if len(grew) == 0 {
		fmt.Fprintf(out, "\nNothing grew much since %s.\n", day)
		return
	}
	fmt.Fprintf(out, "\nGrew since %s\n", day)
	for _, g := range grew[:min(5, len(grew))] {
		fmt.Fprintf(out, "%10s  %s\n", "+"+ui.Size(g.size), shortPath(g.path, home))
	}
}
