// Package cmd holds the sef commands, one file per command.
package cmd

import (
	"fmt"
	"os"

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

// Execute runs the command the user typed, or shows the menu when there is none.
func Execute() error {
	groupCommands(rootCmd)
	if wantsMenu(os.Args[1:]) {
		args, err := showMenu(rootCmd)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
		if err != nil || len(args) == 0 {
			return err
		}
		rootCmd.SetArgs(args)
	}
	return rootCmd.Execute()
}
