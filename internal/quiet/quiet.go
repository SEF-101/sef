// Package quiet stops Bubble Tea from asking the terminal for its background
// color whenever sef starts. Terminals that don't answer would hold up every
// command for 5 seconds, and sef doesn't use the answer.
//
// This has to run before Bubble Tea's own init. Go starts packages in order of
// import path once the packages they import are ready, so this one must import
// nothing but Lip Gloss.
package quiet

import "github.com/charmbracelet/lipgloss"

func init() { lipgloss.SetHasDarkBackground(true) }
