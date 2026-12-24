package ui

import "testing"

func TestPaint(t *testing.T) {
	for depth, want := range map[int]string{
		0:  "SEF",
		8:  "\x1b[38;5;68mSEF\x1b[0m",
		24: "\x1b[38;2;95;152;231mSEF\x1b[0m",
	} {
		if got := (Painter{depth}).Text("#5F98E7", "SEF"); got != want {
			t.Errorf("depth %d: got %q, want %q", depth, got, want)
		}
	}
}
