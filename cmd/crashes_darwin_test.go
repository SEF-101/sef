package cmd

import (
	"strings"
	"testing"
)

func TestReadCrash(t *testing.T) {
	ips := func(more string) string {
		return `{"app_name":"Slack Helper (Renderer)","timestamp":"2026-12-24 23:02:48.00 -0600",` + more + `}` + "\n{}"
	}
	c, ok := readCrash("a.ips", strings.NewReader(ips(`"platform":1,"is_first_party":0,"bug_type":"309"`)))
	if !ok || c.app != "Slack" || c.froze || c.system || c.when.IsZero() {
		t.Errorf("got %+v, %v", c, ok)
	}
	if c, ok := readCrash("a.ips", strings.NewReader(ips(`"bug_type":"210"`))); !ok || !c.whole {
		t.Errorf("got %+v, %v", c, ok)
	}
	for _, more := range []string{`"platform":7,"bug_type":"309"`, `"bug_type":"298"`} {
		if c, ok := readCrash("a.ips", strings.NewReader(ips(more))); ok {
			t.Errorf("%s counted as %+v", more, c)
		}
	}
	const diag = "Date/Time:        2026-12-24 17:37:23.802 -0600\nCommand:          Safari\nEvent:            "
	if c, ok := readCrash("a.diag", strings.NewReader(diag+"hang\n")); !ok || !c.froze || c.app != "Safari" {
		t.Errorf("got %+v, %v", c, ok)
	}
	if _, ok := readCrash("a.cpu_resource.diag", strings.NewReader(diag+"cpu usage\n")); ok {
		t.Error("using a lot of power isn't a crash")
	}
}
