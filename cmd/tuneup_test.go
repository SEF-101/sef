package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTuneupReport(t *testing.T) {
	before := []finding{{Name: "Disk", Value: "10 GB free"}, {Name: "Battery", Value: "Fine"}, {Name: "Startup", Value: "9 items"}}
	after := updated(before, []finding{{Name: "Disk", Value: "50 GB free"}, {Name: "Startup", Value: "?", Status: unknown}})
	changed := changes(before, after)
	if len(changed) != 1 || changed[0] != (change{"Disk", "10 GB free", "50 GB free"}) {
		t.Errorf("changes = %+v", changed)
	}
	data := newReport("Pat", time.Now(), []reportGroup{{"This computer", after}})
	data.Title, data.Done, data.Changes = "Computer tune-up", []string{"Cleared 40 GB"}, changed
	path := filepath.Join(t.TempDir(), "r.html")
	if _, err := saveReport(path, data); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(page), "<h1>Computer tune-up</h1>", "What was done", "Cleared 40 GB", "Before and after", "10 GB free")
}

func TestJudgeStartup(t *testing.T) {
	for on, want := range map[int]status{0: good, 1: good, 9: good, 10: warn} {
		if got := judgeStartup(on); got.Status != want {
			t.Errorf("%d items: got status %d, want %d", on, got.Status, want)
		}
	}
	if got := biggestFolders([]spaceItem{{path: "/h/Music"}, {path: "/h/Documents", size: 2e9}, {path: "/h/Movies", size: 3e9}}); got != "Movies 3.0 GB, Documents 2.0 GB" {
		t.Errorf("biggest folders = %q", got)
	}
}
