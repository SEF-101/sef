package cmd

import (
	"testing"
	"time"
)

func TestAddUpCrashes(t *testing.T) {
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.Local)
	found := []crash{{app: "A", when: now}, {app: "B", when: now}, {app: "B", when: now.Add(-3 * time.Hour), froze: true}, {app: "B", when: now},
		{app: "part", when: now, system: true}, {app: "part", when: now, system: true}, {app: "part", when: now, system: true}, {app: "part", when: now, system: true}}
	apps := addUpCrashes(found)
	if apps[1].name != "B" || apps[1].often() != "crashed 2 times and froze once" {
		t.Errorf("got %+v", apps)
	}
	if f := judgeCrashes(apps); f.Status != warn || f.Value != "B crashed 2 times and froze once in 14 days" {
		t.Errorf("got %+v", f)
	}
	if f := judgeCrashes(addUpCrashes(found[4:])); f.Status != good {
		t.Errorf("a part of the system isn't an app's problem: %+v", f)
	}
	if f := judgeCrashes(addUpCrashes(append(found, crash{app: "This Mac", when: now, whole: true}))); f.Value != "This Mac went down once in 14 days" {
		t.Errorf("got %+v", f)
	}
	if got := daysAgo(now.Add(-2*time.Hour), now); got != "yesterday" {
		t.Errorf("got %s", got)
	}
}
