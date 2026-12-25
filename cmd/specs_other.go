//go:build !darwin && !windows

package cmd

import "context"

// Only Mac and Windows have specs so far.
var specsChecks []check

func checkBattery(context.Context) ([]finding, error) { return nil, nil }
