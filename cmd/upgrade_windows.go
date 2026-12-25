package cmd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

const upgradeCovers = "On Windows this covers every app that winget knows, however it was installed. Apps from\n" +
	"the Microsoft Store update in the Store."

func findUpgrades(ctx context.Context) ([]upgrade, error) {
	if _, err := exec.LookPath("winget"); err != nil {
		return nil, errNoWinget
	}
	text, err := exec.CommandContext(ctx, "winget", "upgrade", "--source", "winget",
		"--accept-source-agreements", "--disable-interactivity").CombinedOutput()
	found := parseWingetTable(string(text))
	if err != nil && len(found) == 0 {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			switch uint32(exit.ExitCode()) {
			case 0x8A15002B, 0x8A150014: // nothing newer, or nothing installed
				return nil, nil
			}
		}
		return nil, fmt.Errorf("couldn't ask winget what is outdated: %s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	return found, nil
}

func installUpgrade(ctx context.Context, u upgrade) error {
	args := []string{"upgrade", "--source", "winget", "--silent", "--disable-interactivity",
		"--accept-package-agreements", "--accept-source-agreements", "--id"}
	text, err := exec.CommandContext(ctx, "winget", append(args, wingetID(u.ids[0])...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	return nil
}
