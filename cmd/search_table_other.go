//go:build !windows

package cmd

import (
	"context"
	"sync/atomic"
)

// addDrive and quickNote are about a shortcut that only Windows has.
func addDrive(context.Context, *fileList, string, *atomic.Int64) bool { return false }

func quickNote() string { return "" }
