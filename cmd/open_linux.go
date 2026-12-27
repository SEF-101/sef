package cmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// gnomePages and kdePages are the pages of each desktop's settings. GNOME moved some of
// them into System, so those have the new way first and the old one after it.
var gnomePages = map[string][]string{
	"settings":      {""},
	"wifi":          {"wifi"},
	"network":       {"network"},
	"vpn":           {"network"},
	"bluetooth":     {"bluetooth"},
	"sound":         {"sound"},
	"display":       {"display"},
	"battery":       {"power"},
	"keyboard":      {"keyboard"},
	"mouse":         {"mouse"},
	"trackpad":      {"mouse"},
	"printers":      {"printers"},
	"notifications": {"notifications"},
	"apps":          {"applications"},
	"defaults":      {"applications", "default-apps"},
	"privacy":       {"privacy"},
	"camera":        {"privacy camera", "camera"},
	"microphone":    {"privacy microphone", "microphone"},
	"users":         {"system users", "user-accounts"},
	"password":      {"system users", "user-accounts"},
	"remote":        {"system remote-desktop", "sharing"},
	"date":          {"system datetime", "datetime"},
	"language":      {"system region", "region"},
	"about":         {"system about", "info-overview", "about"},
}

var kdePages = map[string]string{
	"settings":      "",
	"wifi":          "kcm_networkmanagement",
	"network":       "kcm_networkmanagement",
	"vpn":           "kcm_networkmanagement",
	"bluetooth":     "kcm_bluetooth",
	"sound":         "kcm_pulseaudio",
	"display":       "kcm_kscreen",
	"battery":       "kcm_powerdevilprofilesconfig",
	"keyboard":      "kcm_keyboard",
	"mouse":         "kcm_mouse",
	"trackpad":      "kcm_touchpad",
	"printers":      "kcm_printer_manager",
	"notifications": "kcm_notifications",
	"defaults":      "kcm_componentchooser",
	"startup":       "kcm_autostart",
	"updates":       "kcm_updates",
	"users":         "kcm_users",
	"password":      "kcm_users",
	"date":          "kcm_clock",
	"language":      "kcm_regionandlang",
	"about":         "kcm_about-distro",
}

// linuxTools are apps for each job. The first one that's installed opens.
var linuxTools = map[string][]string{
	"tasks":    {"gnome-system-monitor", "plasma-systemmonitor", "resources", "xfce4-taskmanager", "mate-system-monitor"},
	"disks":    {"gnome-disks", "partitionmanager", "gparted"},
	"storage":  {"baobab", "filelight"},
	"logs":     {"gnome-logs", "ksystemlog"},
	"updates":  {"update-manager", "gnome-software --mode=updates", "plasma-discover --mode Update"},
	"firewall": {"gufw", "firewall-config"},
	"devices":  {"hardinfo2", "hardinfo"},
	"printers": {"system-config-printer"},
	"sound":    {"pavucontrol"},
}

func hasPlace(name string) bool { return placeCommand(name) != nil }

// placeCommand is what opens a place, or nothing when this computer has no app for it.
func placeCommand(name string) []string {
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	if strings.Contains(desktop, "kde") && installed("systemsettings") {
		if page, ok := kdePages[name]; ok {
			return strings.Fields("systemsettings " + page)
		}
	} else if installed("gnome-control-center") {
		if page, ok := gnomePage(name, gnomeList()); ok {
			return strings.Fields("gnome-control-center " + page)
		}
	}
	for _, tool := range linuxTools[name] {
		if command := strings.Fields(tool); installed(command[0]) {
			return command
		}
	}
	return nil
}

func gnomePage(name string, list []string) (string, bool) {
	for _, page := range gnomePages[name] {
		first, _, _ := strings.Cut(page, " ")
		if first == "" || slices.Contains(list, first) {
			return page, true
		}
	}
	return "", false
}

var gnomeListed []string

// gnomeList are the pages this version of GNOME has.
func gnomeList() []string {
	if gnomeListed == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		text, _ := english(ctx, "gnome-control-center", "--list")
		gnomeListed = append(strings.Fields(text), "") // never nil, so it only asks once
	}
	return gnomeListed
}

func installed(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

func openPlace(name string) error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("no desktop is running here")
	}
	command := placeCommand(name)
	c := exec.Command(command[0], command[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // stays open when the terminal closes
	if err := c.Start(); err != nil {
		return err
	}
	// These run until their window closes, so only wait long enough to see a failure.
	failed := make(chan error, 1)
	go func() { failed <- c.Wait() }()
	select {
	case err := <-failed:
		return err
	case <-time.After(time.Second):
		return nil
	}
}
