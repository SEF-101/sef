//go:build !darwin && !windows

package cmd

// Only Mac and Windows have checks so far.
var checkupChecks []check
