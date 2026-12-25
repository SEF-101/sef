package cmd

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var securityChecks = []check{
	{"System", checkLinuxVersion},
	{"Sign-in", checkSignIn},
	{"Disk encryption", checkEncryption},
	{"Firewall", checkFirewall},
	{"App limits", checkAppLimits},
	{"Auto updates", checkAutoUpdates},
	{"Screen lock", checkScreenLock},
	{"Remote access", checkRemote},
}

func checkLinuxVersion(context.Context) ([]finding, error) {
	about := osRelease()
	return []finding{judgeLinuxVersion(about, readText("/usr/share/distro-info/"+about["ID"]+".csv"), time.Now())}, nil
}

// judgeLinuxVersion looks up when support ends in a list that Ubuntu and Debian keep up to
// date on the computer itself.
func judgeLinuxVersion(about map[string]string, list string, now time.Time) finding {
	f := finding{Name: "System", Value: about["PRETTY_NAME"], Status: info}
	reader := csv.NewReader(strings.NewReader(list))
	reader.FieldsPerRecord = -1 // older versions leave out the last ones
	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 || about["VERSION_ID"] == "" {
		return f
	}
	column := map[string]int{}
	for i, name := range rows[0] {
		column[name] = i
	}
	for _, row := range rows[1:] {
		if len(row) <= max(column["version"], column["eol"]) {
			continue
		}
		// "24.04 LTS" in the list is 24.04 here.
		if version, _, _ := strings.Cut(row[column["version"]], " "); version != about["VERSION_ID"] {
			continue
		}
		end := row[column["eol"]]
		// Debian's fixes go on for a while, made by another team.
		if i, ok := column["eol-lts"]; ok && i < len(row) && row[i] != "" {
			end = row[i]
		}
		until, err := time.Parse(time.DateOnly, end)
		if err != nil {
			return f
		}
		if now.Before(until) {
			f.Status, f.Value = good, f.Value+", with security fixes until "+until.Format("January 2006")
			return f
		}
		f.Status, f.Value = bad, f.Value+", which no longer gets regular security fixes"
		f.Advice = "Back up, then upgrade to a newer version."
		return f
	}
	return f
}

// checkSignIn only has something to say when the computer lets anyone in.
func checkSignIn(context.Context) ([]finding, error) {
	for _, file := range loginSettings {
		if on := strings.ToLower(parseSettings(strings.ReplaceAll(readText(file), " ", ""))["AutomaticLoginEnable"]); on == "true" || on == "1" {
			return []finding{{Name: "Sign-in", Value: "Signs in by itself, so anyone who turns it on gets in", Status: warn,
				Advice: "Turn off automatic login in Settings > System > Users."}}, nil
		}
	}
	return nil, nil
}

var loginSettings = []string{"/etc/gdm3/custom.conf", "/etc/gdm3/daemon.conf", "/etc/gdm/custom.conf"}

func checkEncryption(ctx context.Context) ([]finding, error) {
	disk, err := output(ctx, "findmnt", "--noheadings", "--nofsroot", "--output", "SOURCE", "/")
	if err != nil {
		return nil, err
	}
	// Everything the system's disk is built on, down to the real one.
	layers, err := output(ctx, "lsblk", "--noheadings", "--inverse", "--output", "TYPE", disk)
	if err != nil {
		return nil, err
	}
	f := finding{Name: "Disk encryption", Value: "On"}
	if !strings.Contains(layers, "crypt") {
		f.Value, f.Status = "Off, so a thief could read the files on it", warn
		f.Advice = "Linux only offers this while installing. Next time you install it, back up first and choose encryption."
	}
	return []finding{f}, nil
}

func checkFirewall(ctx context.Context) ([]finding, error) {
	f := finding{Name: "Firewall", Value: "On"}
	if parseSettings(readText("/etc/ufw/ufw.conf"))["ENABLED"] == "yes" || isActive(ctx, "firewalld") || isActive(ctx, "nftables") {
		return []finding{f}, ctx.Err()
	}
	f.Value, f.Status = "Off", warn
	f.Advice = "Turn it on with: sef secure"
	return []finding{f}, ctx.Err()
}

func isActive(ctx context.Context, service string) bool {
	return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", service).Run() == nil
}

func checkAppLimits(context.Context) ([]finding, error) {
	f := finding{Name: "App limits"}
	switch {
	case readText("/sys/module/apparmor/parameters/enabled") == "Y":
		f.Value = "AppArmor keeps apps to what they need"
	case readText("/sys/fs/selinux/enforce") == "1":
		f.Value = "SELinux keeps apps to what they need"
	default:
		f.Value, f.Status = "Nothing keeps apps from each other's files", warn
		f.Advice = "Ubuntu and Debian come with AppArmor turned on, so find out why it's off here."
	}
	return []finding{f}, nil
}

func checkAutoUpdates(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "apt-config", "dump", "APT::Periodic::Unattended-Upgrade")
	if errors.Is(err, exec.ErrNotFound) {
		return []finding{{Name: "Auto updates", Value: "Can't be checked on this kind of Linux", Status: unknown}}, nil
	}
	if err != nil {
		return nil, err
	}
	_, missing := os.Stat("/usr/bin/unattended-upgrade")
	timer := exec.CommandContext(ctx, "systemctl", "is-enabled", "--quiet", "apt-daily-upgrade.timer").Run() == nil
	return []finding{judgeAutoUpdates(text, missing == nil, timer)}, ctx.Err()
}

// judgeAutoUpdates reads a line such as: APT::Periodic::Unattended-Upgrade "1";
func judgeAutoUpdates(text string, installed, timer bool) finding {
	f := finding{Name: "Auto updates", Value: "Security fixes install by themselves"}
	_, days, _ := strings.Cut(text, `"`)
	days, _, _ = strings.Cut(days, `"`)
	if days == "" || days == "0" || !installed || !timer {
		f.Value, f.Status = "Security fixes don't install by themselves", warn
		f.Advice = "Turn them on with: sef secure"
	}
	return f
}

func checkScreenLock(ctx context.Context) ([]finding, error) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return []finding{{Name: "Screen lock", Value: "No desktop is running here, so there's nothing to lock", Status: info}}, nil
	}
	if !strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "gnome") {
		return []finding{{Name: "Screen lock", Value: "Can't be checked on this desktop. Look in its settings", Status: unknown}}, nil
	}
	const place = "org.gnome.desktop.screensaver"
	asks, err := output(ctx, "gsettings", "get", place, "lock-enabled")
	if err != nil {
		return nil, err
	}
	after, err := output(ctx, "gsettings", "get", place, "lock-delay") // such as "uint32 30"
	if err != nil {
		return nil, err
	}
	seconds, err := strconv.Atoi(strings.TrimPrefix(after, "uint32 "))
	return []finding{judgeScreenLock(asks == "true", time.Duration(seconds)*time.Second,
		"Have it lock sooner in Settings > Privacy & Security > Screen Lock.")}, err
}

func checkRemote(ctx context.Context) ([]finding, error) {
	var on []string
	// Newer versions only start SSH once someone connects, and until then it's a socket.
	if isActive(ctx, "ssh") || isActive(ctx, "sshd") || isActive(ctx, "ssh.socket") || isActive(ctx, "sshd.socket") {
		on = append(on, "SSH")
	}
	desktop, _ := output(ctx, "gsettings", "get", "org.gnome.desktop.remote-desktop.rdp", "enable")
	if desktop == "true" || isActive(ctx, "xrdp") {
		on = append(on, "Remote Desktop")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var programs []string
	for _, dir := range append(appFolders(), "/opt", "/opt/google") {
		entries, _ := os.ReadDir(dir) // most computers don't have them all
		for _, entry := range entries {
			programs = append(programs, strings.ReplaceAll(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), "-", " "))
		}
	}
	return judgeRemote(on, remoteToolsIn(programs), "Settings > System, or with: sef secure"), nil
}
