// Package cmd holds the sef commands, one file per command.
package cmd

import (
	"github.com/spf13/cobra"
)

// version is set at release time by GoReleaser.
var version = "dev"

var rootCmd = &cobra.Command{
	Use:          "sef",
	Short:        "Convenient things, one command away",
	Version:      version,
	SilenceUsage: true,
}

// Execute runs the command the user typed.
func Execute() error {
	return rootCmd.Execute()
}
