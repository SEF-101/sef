package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

// terminalDepth turns on color codes, which older Windows consoles leave off.
func terminalDepth(file *os.File) int {
	console := windows.Handle(file.Fd())
	var mode uint32
	if windows.GetConsoleMode(console, &mode) != nil ||
		windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return 0
	}
	return 24
}
