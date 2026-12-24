package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJudging(t *testing.T) {
	const gb = int64(1e9)
	for _, test := range []struct {
		name string
		got  finding
		want status
	}{
		{"roomy disk", judgeDisk(500*gb, 1000*gb), good},
		{"filling disk", judgeDisk(150*gb, 1000*gb), warn},
		{"full disk", judgeDisk(20*gb, 1000*gb), bad},
		{"fine memory", judgeMemory(16<<30, 1<<30, good), good},
		{"spilled memory", judgeMemory(16<<30, 12<<30, good), warn},
		{"critical memory", judgeMemory(16<<30, 12<<30, bad), bad},
		{"new battery", judgeBattery(100, 10), good},
		{"worn battery", judgeBattery(75, 900), warn},
		{"dead battery", judgeBattery(40, 0), bad},
		{"no updates", judgeUpdates(0), good},
		{"updates", judgeUpdates(3), warn},
		{"long uptime", judgeUptime(20 * 24 * time.Hour), warn},
	} {
		if test.got.Status != test.want {
			t.Errorf("%s: got status %d, want %d", test.name, test.got.Status, test.want)
		}
	}
}

func TestJudgeProcessesGroupsByApp(t *testing.T) {
	found := judgeProcesses([]process{{"Browser", 30, 5}, {"Editor", 35, 100}, {"Browser", 20, 5}})
	if !strings.HasPrefix(found[0].Value, "Browser 50%") || found[0].Status != warn || !strings.HasPrefix(found[0].Advice, "Browser") {
		t.Errorf("busiest = %+v", found[0])
	}
	if !strings.HasPrefix(found[1].Value, "Editor") {
		t.Errorf("most memory = %+v", found[1])
	}
}

func TestDiagnose(t *testing.T) {
	answered := []time.Duration{time.Millisecond}
	home := network{device: "en0", router: "192.168.1.1", pinged: 1, pings: answered}
	silent := network{device: "en0", router: "192.168.1.1", pinged: 1}
	for _, test := range []struct {
		n    network
		r    reach
		want string
	}{
		{home, reach{time.Millisecond, true, true}, "works"},
		{silent, reach{time.Millisecond, true, true}, "works"},
		{home, reach{time.Millisecond, false, false}, "DNS"},
		{home, reach{time.Millisecond, true, false}, "blocking"},
		{home, reach{}, "provider"},
		{silent, reach{}, "between this computer and the router"},
		{network{}, reach{}, "on this computer"},
		{network{device: "utun3"}, reach{}, "no router"},
	} {
		if got := diagnose(test.n, test.r); !strings.Contains(got.Value, test.want) {
			t.Errorf("diagnose(%+v, %+v) = %q, want %q", test.n, test.r, got.Value, test.want)
		}
	}
}

func TestReport(t *testing.T) {
	data := newReport("<Pat>", time.Now(), []reportGroup{{"This computer", []finding{
		{Name: "Updates", Value: "3 waiting", Status: warn},
		{Name: "Disk", Value: "Full", Status: bad, Run: "sef clean"},
		{Name: "Local address", Value: "10.0.0.5", Status: info, Private: true},
	}}})
	if len(data.Fix) != 2 || data.Fix[0].Name != "Disk" {
		t.Errorf("fixes = %+v, want the disk first", data.Fix)
	}
	path := filepath.Join(t.TempDir(), "report.html")
	if _, err := saveReport(path, data); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"10.0.0.5", "<Pat>", "sef clean"} {
		if strings.Contains(string(page), leak) {
			t.Errorf("report contains %q", leak)
		}
	}
	if _, err := saveReport(path, data); err == nil {
		t.Error("saving over an existing report should fail")
	}
}
