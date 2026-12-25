package cmd

import (
	"strings"
	"testing"
)

func TestReadingWindowsSecurity(t *testing.T) {
	number := func(n int) *int { return &n }
	for state, want := range map[*int]status{nil: unknown, number(0): warn, number(1): good, number(2): warn, number(3): good, number(5): warn} {
		if got := judgeBitLocker(state); got.Status != want {
			t.Errorf("BitLocker: got %+v", got)
		}
	}
	defender, other := securityProduct{"Defender", 0x61100}, securityProduct{"Other", 0x60000}
	if got := judgeAntivirus([]securityProduct{other, defender}); got.Status != good || got.Value != "Defender is on" {
		t.Errorf("got %+v", got)
	}
	defender.State |= productOutdated
	if got := judgeAntivirus([]securityProduct{defender}); got.Status != warn {
		t.Errorf("got %+v", got)
	}
	if got := judgeAntivirus([]securityProduct{other}); got.Status != bad {
		t.Errorf("got %+v", got)
	}
	if got := judgeWindowsFirewall([]string{"Public"}, nil); got.Status != warn || !strings.Contains(got.Value, "public") {
		t.Errorf("got %+v", got)
	}
	if got := judgeWindowsFirewall([]string{"Public"}, []securityProduct{{"Other", productOn}}); got.Status != good {
		t.Errorf("got %+v", got)
	}
	for _, f := range (windowsSettings{Name: "Windows 11", Build: 26100, AsksAdmin: true}).judge() {
		if f.Status != good {
			t.Errorf("got %+v", f)
		}
	}
	for _, f := range (windowsSettings{Name: "Windows 10", Build: 19045, SignsInAlone: true, NoWakeLock: true, Paused: true}).judge() {
		if f.Status == good || f.Advice == "" {
			t.Errorf("got %+v", f)
		}
	}
}
