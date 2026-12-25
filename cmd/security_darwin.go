package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var securityChecks = []check{
	{"System", checkMacVersion},
	{"Disk encryption", checkFileVault},
	{"Firewall", checkFirewall},
	{"Mac protections", checkProtections},
	{"Auto updates", checkAutoUpdates},
	{"Screen lock", checkScreenLock},
	{"Remote access", checkRemote},
}

func checkMacVersion(ctx context.Context) ([]finding, error) {
	version, err := output(ctx, "sw_vers", "-productVersion")
	if err != nil {
		return nil, err
	}
	return []finding{judgeMacVersion(version, time.Now())}, nil
}

func checkFileVault(ctx context.Context) ([]finding, error) {
	// It exits with an error when FileVault is off, so go by what it says.
	text, _ := output(ctx, "fdesetup", "status")
	f, err := judgeFileVault(text)
	return []finding{f}, err
}

func judgeFileVault(text string) (finding, error) {
	f := finding{Name: "Disk encryption", Value: "FileVault is on"}
	switch {
	case strings.Contains(text, "Encryption in progress"):
		f.Value = "FileVault is on and still encrypting"
	case strings.Contains(text, "FileVault is On"):
	case strings.Contains(text, "FileVault is Off"), strings.Contains(text, "Decryption in progress"):
		f.Value, f.Status = "FileVault is off, so a thief could read the files on it", warn
		f.Advice = "Turn on FileVault in System Settings > Privacy & Security, and keep the recovery key somewhere safe."
	default:
		return f, fmt.Errorf("unexpected FileVault status: %q", text)
	}
	return f, nil
}

func checkFirewall(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "/usr/libexec/ApplicationFirewall/socketfilterfw", "--getglobalstate")
	if err != nil {
		return nil, err
	}
	f, err := judgeFirewall(text)
	return []finding{f}, err
}

// judgeFirewall reads "Firewall is enabled. (State = 1)". 0 is off and 2 blocks everything.
func judgeFirewall(text string) (finding, error) {
	f := finding{Name: "Firewall", Value: "On"}
	match := regexp.MustCompile(`State = (\d)`).FindStringSubmatch(text)
	if match == nil {
		return f, fmt.Errorf("unexpected firewall state: %q", text)
	}
	if match[1] == "0" {
		f.Value, f.Status = "Off", warn
		f.Advice = "Turn it on in System Settings > Network > Firewall."
	}
	return f, nil
}

// checkProtections looks at the two that come turned on: one checks new apps, and the
// other keeps the system's own files from being changed.
func checkProtections(ctx context.Context) ([]finding, error) {
	// spctl exits with an error when it's off, so go by what they say.
	apps, _ := output(ctx, "spctl", "--status")
	system, err := output(ctx, "csrutil", "status")
	if err != nil {
		return nil, err
	}
	f, err := judgeProtections(apps, system)
	return []finding{f}, err
}

func judgeProtections(apps, system string) (finding, error) {
	f := finding{Name: "Mac protections", Value: "Checks new apps and guards system files"}
	appsOff, systemOff := strings.Contains(apps, "disabled"), !strings.Contains(system, "status: enabled")
	switch {
	case !appsOff && !strings.Contains(apps, "enabled"):
		return f, fmt.Errorf("unexpected Gatekeeper status: %q", apps)
	case systemOff:
		f.Value, f.Status = "System Integrity Protection is off", bad
		f.Advice = "Start up in macOS Recovery, open Terminal and run: csrutil enable"
		if appsOff {
			f.Value = "Gatekeeper and System Integrity Protection are off"
			f.Advice += ". Then run: sudo spctl --global-enable"
		}
	case appsOff:
		f.Value, f.Status = "Gatekeeper is off, so any app can open without being checked", bad
		f.Advice = "In System Settings > Privacy & Security, allow apps only from the App Store and known developers."
	}
	return f, nil
}

func checkAutoUpdates(ctx context.Context) ([]finding, error) {
	f := finding{Name: "Auto updates", Value: "Security fixes install by themselves"}
	for _, key := range []string{"AutomaticCheckEnabled", "CriticalUpdateInstall"} {
		value, err := output(ctx, "defaults", "read", "/Library/Preferences/com.apple.SoftwareUpdate", key)
		if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
			return nil, err
		}
		// A missing key means it was never changed, and it comes turned on.
		if value == "0" {
			f.Value, f.Status = "Security fixes don't install by themselves", warn
			f.Advice = "Turn on automatic updates in System Settings > General > Software Update."
		}
	}
	return []finding{f}, ctx.Err()
}

func checkScreenLock(ctx context.Context) ([]finding, error) {
	// It answers on the error output.
	text, err := exec.CommandContext(ctx, "sysadminctl", "-screenLock", "status").CombinedOutput()
	if err != nil {
		return nil, err
	}
	asks, after, err := parseScreenLock(string(text))
	if err != nil {
		return nil, err
	}
	return []finding{judgeScreenLock(asks, after, "Have it ask sooner in System Settings > Lock Screen.")}, nil
}

// parseScreenLock reads "screenLock delay is 300 seconds", "... is immediate" or "screenLock is off".
func parseScreenLock(text string) (asks bool, after time.Duration, err error) {
	switch match := regexp.MustCompile(`delay is (\d+)`).FindStringSubmatch(text); {
	case match != nil:
		seconds, err := strconv.Atoi(match[1])
		return true, time.Duration(seconds) * time.Second, err
	case strings.Contains(text, "immediate"):
		return true, 0, nil
	case strings.Contains(text, "screenLock is off"):
		return false, 0, nil
	}
	return false, 0, fmt.Errorf("unexpected screen lock status: %q", text)
}

func checkRemote(ctx context.Context) ([]finding, error) {
	var on []string
	for _, service := range []struct{ id, name string }{
		{"com.openssh.sshd", "Remote Login"},
		{"com.apple.screensharing", "Screen Sharing"},
	} {
		// It only knows about services that are turned on.
		if _, err := output(ctx, "launchctl", "print", "system/"+service.id); err == nil {
			on = append(on, service.name)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var programs []string
	for _, folder := range []string{"/Applications", "/Library/PrivilegedHelperTools"} {
		entries, err := os.ReadDir(folder)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for _, entry := range entries {
			// An uninstaller can stay behind after its program is gone.
			if !strings.Contains(entry.Name(), "Uninstaller") {
				programs = append(programs, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
			}
		}
	}
	// Chrome Remote Desktop has no app, only a file that says it's turned on.
	if _, err := os.Stat("/Library/PrivilegedHelperTools/org.chromium.chromoting.me2me_enabled"); err == nil {
		programs = append(programs, "Chrome Remote Desktop")
	}
	return judgeRemote(on, remoteToolsIn(programs), "System Settings > General > Sharing"), nil
}
