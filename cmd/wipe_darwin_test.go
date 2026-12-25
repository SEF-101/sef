package cmd

import (
	"testing"
	"time"
)

func TestJudgeBackup(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	for path, want := range map[string]status{
		"/Volumes/Backup/2026-12-24-101112.backup/2026-12-24-101112.backup": good,
		"/Volumes/Backup/2026-10-01-101112.backup":                          warn,
		"": warn,
	} {
		if f := judgeBackup(path, now); f.Status != want {
			t.Errorf("%s: %+v", path, f)
		}
	}
}

func TestOldMacsEraseFromRecovery(t *testing.T) {
	if _, way := wipeSteps([]finding{{Name: "Erasing", Status: info}, {Name: "Disk encryption", Status: warn}}); way.page != "" || len(way.what) == 0 {
		t.Errorf("got %+v", way)
	}
}
