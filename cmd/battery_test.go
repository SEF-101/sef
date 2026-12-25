package cmd

import (
	"testing"
	"time"
)

func TestJudgeCharge(t *testing.T) {
	for want, f := range map[string]finding{
		"89%, charging, about 39 minutes until full":   judgeCharge(89, true, true, 39*time.Minute),
		"50%, on battery, about 2 hours 1 minute left": judgeCharge(50, false, false, 121*time.Minute),
		"50%, on battery":                  judgeCharge(50, false, false, 0),
		"100%, plugged in and full":        judgeCharge(100, true, false, 0),
		"80%, plugged in but not charging": judgeCharge(80, true, false, 0),
	} {
		if f.Value != want {
			t.Errorf("got %s, want %s", f.Value, want)
		}
	}
}

func TestJudgeEnergy(t *testing.T) {
	got := judgeEnergy([]process{{name: "A", cpu: 10}, {name: "B", cpu: 30}, {name: "A", cpu: 50}, {name: "C", cpu: 1}})
	if got.Value != "A 66%, B 33%" {
		t.Errorf("got %s", got.Value)
	}
	if got := judgeEnergy(nil); got.Value != "Nothing much" {
		t.Errorf("got %s", got.Value)
	}
}
