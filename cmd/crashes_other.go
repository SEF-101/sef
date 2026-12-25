//go:build !darwin && !windows

package cmd

import (
	"context"
	"time"
)

func findCrashes(context.Context, time.Time) ([]crash, error) { return nil, nil }
