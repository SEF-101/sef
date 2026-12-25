package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/SEF-101/sef/internal/config"
	"github.com/SEF-101/sef/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	var dryRun, yes, keepSettings bool

	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove sef from this computer",
		Long: "Remove sef and its settings. Shows what will go and asks first.\n" +
			"Reports you saved stay where they are.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			program, err := installedProgram()
			if err != nil {
				return err
			}
			if err := checkInstalled(program); err != nil {
				return err
			}
			settings, err := config.Path()
			if err != nil {
				return err
			}
			if _, err := os.Lstat(settings); keepSettings || errors.Is(err, fs.ErrNotExist) {
				settings = ""
			}
			history, err := historyPath()
			if err != nil {
				return err
			}
			if _, err := os.Lstat(history); keepSettings || errors.Is(err, fs.ErrNotExist) {
				history = ""
			}
			checkups, err := checkupsPath()
			if err != nil {
				return err
			}
			if _, err := os.Lstat(checkups); keepSettings || errors.Is(err, fs.ErrNotExist) {
				checkups = ""
			}
			tidied, err := tidyPath()
			if err != nil {
				return err
			}
			if _, err := os.Lstat(tidied); keepSettings || errors.Is(err, fs.ErrNotExist) {
				tidied = ""
			}
			watched, err := watchPath()
			if err != nil {
				return err
			}
			if _, err := os.Lstat(watched); keepSettings || errors.Is(err, fs.ErrNotExist) {
				watched = ""
			}
			// The speech model and the list of files for search, which can be made again.
			cache, err := cacheDir()
			if err != nil || !isFolder(cache) {
				cache = ""
			}
			pathEntry, err := hasPathEntry(filepath.Dir(program))
			if err != nil {
				return err
			}

			fmt.Fprintln(out, "This removes:")
			fmt.Fprintln(out, "  Program   ", program)
			if settings != "" {
				fmt.Fprintln(out, "  Settings  ", settings)
			}
			if history != "" {
				fmt.Fprintln(out, "  Saved scan", history)
			}
			if checkups != "" {
				fmt.Fprintln(out, "  Checkups  ", checkups)
			}
			if tidied != "" {
				fmt.Fprintln(out, "  Tidy undo ", tidied)
			}
			if watched != "" {
				fmt.Fprintln(out, "  Watch log ", watched)
			}
			if cache != "" {
				fmt.Fprintf(out, "  Downloads  %s (%s)\n", cache, ui.Size(folderSize(cache)))
			}
			if pathEntry {
				fmt.Fprintln(out, "  PATH entry", filepath.Dir(program))
			}
			fmt.Fprintln(out)
			if dryRun {
				fmt.Fprintln(out, "Dry run: nothing was removed.")
				return nil
			}
			if !yes && !ui.Confirm(cmd.InOrStdin(), out, "Uninstall sef?") {
				fmt.Fprintln(out, "Nothing was removed.")
				return nil
			}

			// The program goes last, so a failure leaves sef there to try again.
			if pathEntry {
				if err := removePathEntry(filepath.Dir(program)); err != nil {
					return err
				}
			}
			for _, file := range []string{settings, history, checkups, tidied, watched} {
				if file == "" {
					continue
				}
				if err := os.Remove(file); err != nil {
					return err
				}
				os.Remove(filepath.Dir(file)) // only works when it is empty
			}
			if cache != "" {
				if err := os.RemoveAll(cache); err != nil {
					return err
				}
			}
			os.Remove(program + ".old") // left by sef update on Windows
			if err := removeProgram(program); err != nil {
				return err
			}
			fmt.Fprintln(out, "sef is uninstalled.")
			if note := leftoverNote(); note != "" {
				fmt.Fprintln(out, note)
			}
			return nil
		},
	}
	uninstall.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would go without removing it")
	uninstall.Flags().BoolVarP(&yes, "yes", "y", false, "uninstall without asking")
	uninstall.Flags().BoolVar(&keepSettings, "keep-settings", false, "leave the settings, saved scan, saved checkups, tidy undo and watch log")
	rootCmd.AddCommand(uninstall)
}

// checkInstalled makes sure the running program is the one the installer put at
// path, so a copy kept somewhere else never removes the wrong thing.
func checkInstalled(path string) error {
	running, err := os.Executable()
	if err != nil {
		return err
	}
	runningInfo, err := os.Stat(running)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && os.SameFile(info, runningInfo) {
		return nil
	}
	return fmt.Errorf("this copy of sef wasn't put here by the installer; to remove it, delete %s", running)
}

// withoutPathEntry drops dir from a Windows PATH and leaves the rest as written.
func withoutPathEntry(path, dir string) (string, bool) {
	var kept []string
	found := false
	for _, entry := range strings.Split(path, ";") {
		if strings.EqualFold(strings.TrimRight(entry, `\`), strings.TrimRight(dir, `\`)) {
			found = true
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, ";"), found
}
