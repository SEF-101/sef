//go:build !darwin && !windows

package cmd

import (
	"context"
	"fmt"
	"runtime"
)

const startupSettings, startupNote = "your system settings", ""

func startupItems(context.Context) ([]startupItem, error) {
	return nil, fmt.Errorf("startup does not work on %s yet", runtime.GOOS)
}

func startupApp(string) (startupItem, bool) { return startupItem{}, false }
