package cmd

import (
	"testing"
	"time"
)

func TestSinceThen(t *testing.T) {
	before := []finding{{Name: "Disk", Value: "50 GB free"}, {Name: "Firewall", Value: "Off", Status: warn}, {Name: "Busiest apps", Value: "A 1%", Status: info},
		{Name: "Memory", Value: "8 GB"}, {Name: "Updates", Value: "?", Status: unknown}, {Name: "Screen lock", Value: "Same", Status: warn}}
	after := []finding{{Name: "Disk", Value: "40 GB free"}, {Name: "Firewall", Value: "On"}, {Name: "Busiest apps", Value: "B 2%", Status: info},
		{Name: "Memory", Value: "8 GB, spilled", Status: warn}, {Name: "Updates", Value: "3 waiting", Status: warn}, {Name: "Screen lock", Value: "Same", Status: warn},
		{Name: "New check", Status: bad}}
	got := sinceThen(before, after)
	if len(got) != 3 || got[0].Name != "Disk" || got[1].After != "On" || got[2].Name != "Memory" {
		t.Errorf("got %+v", got)
	}
}

func TestLastVisit(t *testing.T) {
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.Local)
	past := []pastCheckup{{When: now.AddDate(0, 0, -9)}, {When: now.AddDate(0, 0, -1)}, {When: now.Add(-time.Hour)}}
	if got := lastVisit(past, now); got != &past[1] {
		t.Errorf("got %+v", got)
	}
	if got := lastVisit(past[2:], now); got != nil {
		t.Errorf("the same day counted as an earlier visit: %+v", got)
	}
}
