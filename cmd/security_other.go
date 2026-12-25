//go:build !darwin && !windows

package cmd

// Only Mac and Windows have security checks so far.
var securityChecks []check
