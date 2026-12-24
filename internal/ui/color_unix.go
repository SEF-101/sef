//go:build !windows

package ui

import "os"

func terminalDepth(*os.File) int {
	if mode := os.Getenv("COLORTERM"); mode == "truecolor" || mode == "24bit" {
		return 24
	}
	return 8
}
