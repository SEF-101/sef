package ui

import (
	"fmt"
	"os"
)

// Painter colors text for one terminal.
type Painter struct{ depth int } // 0 is no color, 8 is 256 colors, 24 is exact

// NewPainter finds out which colors file can show. Files and pipes get none.
func NewPainter(file *os.File) Painter {
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("NO_COLOR") != "" {
		return Painter{}
	}
	return Painter{terminalDepth(file)}
}

// Text colors text with a hex color such as #5F98E7.
func (p Painter) Text(hex, text string) string { return p.paint(38, hex, text) }

// Swatch is a small block filled with a hex color.
func (p Painter) Swatch(hex string) string {
	if p.depth == 0 {
		return ""
	}
	return p.paint(48, hex, "    ") + "  "
}

func (p Painter) paint(layer int, hex, text string) string {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil || p.depth == 0 {
		return text
	}
	if p.depth == 24 {
		return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm%s\x1b[0m", layer, r, g, b, text)
	}
	return fmt.Sprintf("\x1b[%d;5;%dm%s\x1b[0m", layer, 16+36*cube(r)+6*cube(g)+cube(b), text)
}

// cube finds the nearest of the six levels that 256-color terminals have.
func cube(value int) int {
	best, distance := 0, 256
	for i, level := range []int{0, 95, 135, 175, 215, 255} {
		if d := max(value-level, level-value); d < distance {
			best, distance = i, d
		}
	}
	return best
}
