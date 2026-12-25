//go:build !darwin && !windows

package cmd

func otherApps([]setupApp) ([]string, error) { return nil, nil }
