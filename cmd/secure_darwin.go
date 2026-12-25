package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const adminNote = "This may ask for your Mac password."

const settingsPage = "x-apple.systempreferences:com.apple."

// secureFixFor leaves encryption to the settings page, because it shows a recovery key
// that the person has to keep.
func secureFixFor(f finding, remote bool) (secureFix, bool) {
	switch f.Name {
	case "Firewall":
		return secureFix{ask: "Turn on the firewall?", script: "/usr/libexec/ApplicationFirewall/socketfilterfw --setglobalstate on"}, true
	case "Auto updates":
		var lines []string
		for _, key := range []string{"AutomaticCheckEnabled", "AutomaticDownload", "ConfigDataInstall", "CriticalUpdateInstall"} {
			lines = append(lines, "defaults write /Library/Preferences/com.apple.SoftwareUpdate "+key+" -bool true")
		}
		return secureFix{ask: "Have security fixes install by themselves?", script: strings.Join(lines, "\n")}, true
	case "Mac protections":
		if !strings.Contains(f.Value, "System Integrity") { // that one needs macOS Recovery
			return secureFix{ask: "Turn Gatekeeper back on?", script: "spctl --global-enable"}, true
		}
	}
	page := map[string]string{
		"System":          "Software-Update-Settings.extension",
		"Disk encryption": "settings.PrivacySecurity.extension?FileVault",
		"Screen lock":     "Lock-Screen-Settings.extension",
		"Remote access":   "Sharing-Settings.extension",
	}[f.Name]
	// A page would open on the screen of the Mac, not in front of someone far away.
	return secureFix{page: settingsPage + page}, page != "" && !remote
}

func runAsAdmin(ctx context.Context, scripts []string) error {
	c := exec.CommandContext(ctx, "sudo", "-p", "Mac password: ", "/bin/sh", "-c", strings.Join(scripts, "\n"))
	c.Stdin = os.Stdin // sudo asks on the terminal itself
	if text, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't make the changes: %s", lastLines(string(text)+"\n"+err.Error(), 2))
	}
	return nil
}
