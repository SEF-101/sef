package ui

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

const barBlue = "#3B82F6"

// Progress draws a loading bar as bytes are written to it. It only shows in a
// terminal, so files and pipes stay clean.
type Progress struct {
	file        *os.File
	paint       Painter
	label       string
	total, done int64
	columns     int
	drawn       time.Time
	width       int // characters in the last line drawn
}

// NewProgress starts a bar. A total of 0 or less means the size isn't known.
func NewProgress(file *os.File, label string, total int64) *Progress {
	p := &Progress{label: label, total: total}
	if term.IsTerminal(file.Fd()) {
		p.file, p.paint, p.columns = file, NewPainter(file), 80
		if columns, _, err := term.GetSize(file.Fd()); err == nil && columns > 0 {
			p.columns = columns
		}
		p.draw()
	}
	return p
}

func (p *Progress) Write(data []byte) (int, error) {
	p.done += int64(len(data))
	if p.file != nil && time.Since(p.drawn) >= 50*time.Millisecond {
		p.draw()
	}
	return len(data), nil
}

// Close draws where the bar ended up and moves to the next line.
func (p *Progress) Close() {
	if p.file != nil {
		p.draw()
		fmt.Fprintln(p.file)
	}
}

func (p *Progress) draw() {
	full, empty, rest := p.parts()
	width := utf8.RuneCountInString(p.label+full+empty+rest) + 2
	// Spaces cover what a longer line left behind.
	fmt.Fprintf(p.file, "\r%s  %s%s%s%s", p.label, p.paint.Text(barBlue, full), empty, rest,
		strings.Repeat(" ", max(0, p.width-width)))
	p.width, p.drawn = width, time.Now()
}

// parts gives the filled part of the bar, the empty part and the text after it.
func (p *Progress) parts() (full, empty, rest string) {
	if p.total <= 0 {
		return "", "", Size(p.done)
	}
	share := min(1, float64(p.done)/float64(p.total))
	rest = fmt.Sprintf("  %3d%%  %s of %s", int(share*100), Size(p.done), Size(p.total))
	// One column stays free, since filling the last one wraps the line.
	size := min(30, p.columns-utf8.RuneCountInString(p.label+rest)-6)
	if size < 5 {
		return "", "", strings.TrimSpace(rest[:6])
	}
	filled := int(share * float64(size))
	return strings.Repeat("█", filled), strings.Repeat("░", size-filled), rest
}
