//go:build !darwin && !windows

package cmd

var wipeChecks []check

func wipeSteps([]finding) ([]wipeStep, eraseWay) { return nil, eraseWay{} }
