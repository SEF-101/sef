package cmd

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestScoreMath(t *testing.T) {
	if got := typical([]float64{2, 0.5, 1, 1}); math.Abs(got-1) > 1e-9 {
		t.Errorf("got %v", got)
	}
	mustContain(t, compareScore(0.4), "40% as fast")
	mustContain(t, compareScore(2), "2.0 times")
	mustContain(t, compareScore(1.01), "about as fast")
}

func TestScoreRuns(t *testing.T) {
	defer func(before time.Duration) { scoreTime = before }(scoreTime)
	scoreTime = 50 * time.Millisecond
	t.Setenv("HOME", t.TempDir())
	var out strings.Builder
	if err := runScore(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	mustContain(t, out.String(), "One core", "All cores", "Memory", "Disk", "Score: ")
}
