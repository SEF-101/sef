package cmd

import (
	"strings"
	"testing"
	"time"
)

func TestJudgeVersions(t *testing.T) {
	december := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	june := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		version string
		now     time.Time
		want    status
	}{
		{"27.3", december, good}, {"26.6.2", december, good}, {"15.7", december, good}, {"14.8", december, bad},
		{"14.8", june, good}, {"13.7", june, bad}, {"28.0", december, good}, {"?", december, unknown},
	} {
		if got := judgeMacVersion(test.version, test.now); got.Status != test.want {
			t.Errorf("macOS %s in %s: got %+v", test.version, test.now.Month(), got)
		}
	}
	if got := judgeWindowsVersion("Microsoft Windows 11 Pro", 26100, false); got.Status != good || got.Value != "Windows 11 Pro" {
		t.Errorf("got %+v", got)
	}
	if got := judgeWindowsVersion("Microsoft Windows 10 Home", 19045, false); got.Status != bad {
		t.Errorf("got %+v", got)
	}
	if got := judgeWindowsVersion("Microsoft Windows Server 2019", 17763, true); got.Status != info {
		t.Errorf("got %+v", got)
	}
}

func TestJudgeScreenLock(t *testing.T) {
	for _, test := range []struct {
		asks  bool
		after time.Duration
		want  status
		text  string
	}{
		{true, 0, good, "as soon as"}, {true, 5 * time.Second, good, "5 seconds"},
		{true, 5 * time.Minute, good, "5 minutes"}, {true, time.Hour, warn, "60 minutes"}, {false, 0, warn, "Never"},
	} {
		if got := judgeScreenLock(test.asks, test.after, "x"); got.Status != test.want || !strings.Contains(got.Value, test.text) {
			t.Errorf("%+v: got %+v", test, got)
		}
	}
}

func TestJudgeRemote(t *testing.T) {
	if got := judgeRemote(nil, nil, ""); len(got) != 1 || got[0].Status != good {
		t.Errorf("got %+v", got)
	}
	tools := remoteToolsIn([]string{"teamviewer host", "ScreenConnect Client (abc)", "Notes"})
	got := judgeRemote([]string{"Remote Login", "Screen Sharing"}, tools, "Settings")
	if len(got) != 2 || got[0].Status != warn || got[1].Value != "ScreenConnect, TeamViewer installed" {
		t.Errorf("got %+v", got)
	}
}

func TestJudgeSecurity(t *testing.T) {
	fine, off := finding{Name: "Firewall"}, finding{Name: "Screen lock", Status: warn}
	old, unsure := finding{Name: "System", Status: bad}, finding{Name: "Remote access", Status: unknown}
	for _, test := range []struct {
		found []finding
		want  status
		text  string
	}{
		{[]finding{fine}, good, "No problems"},
		{[]finding{fine, unsure}, unknown, "Not everything"},
		{[]finding{old, off, unsure}, bad, "To look at: System, Screen lock"},
	} {
		if got := judgeSecurity(test.found); got.Status != test.want || !strings.HasPrefix(got.Value, test.text) {
			t.Errorf("got %+v, want %q", got, test.text)
		}
	}
	for _, c := range fullChecks() {
		if c.name == "Security" {
			t.Error("reports would show security twice")
		}
	}
}
