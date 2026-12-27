package cmd

import (
	"fmt"
	"os/exec"
	"strings"
)

const (
	systemApps   = "/System/Applications/"
	systemTools  = systemApps + "Utilities/"
	privacyPages = settingsPage + "settings.PrivacySecurity.extension"
)

// placeTargets are apps, folders, and pages of System Settings.
var placeTargets = map[string]string{
	"settings":      systemApps + "System Settings.app",
	"wifi":          settingsPage + "wifi-settings-extension",
	"network":       settingsPage + "Network-Settings.extension",
	"vpn":           settingsPage + "NetworkExtensionSettingsUI.NESettingsUIExtension",
	"bluetooth":     settingsPage + "BluetoothSettings",
	"sound":         settingsPage + "Sound-Settings.extension",
	"display":       settingsPage + "Displays-Settings.extension",
	"battery":       settingsPage + "Battery-Settings.extension",
	"keyboard":      settingsPage + "Keyboard-Settings.extension",
	"mouse":         settingsPage + "Mouse-Settings.extension",
	"trackpad":      settingsPage + "Trackpad-Settings.extension",
	"printers":      settingsPage + "Print-Scan-Settings.extension",
	"notifications": settingsPage + "Notifications-Settings.extension",
	"apps":          "/Applications",
	"startup":       settingsPage + "LoginItems-Settings.extension",
	"storage":       settingsPage + "settings.Storage",
	"updates":       updatesPage,
	"privacy":       privacyPages,
	"camera":        privacyPages + "?Privacy_Camera",
	"microphone":    privacyPages + "?Privacy_Microphone",
	"security":      privacyPages + "?Security",
	"firewall":      settingsPage + "Network-Settings.extension?Firewall",
	"users":         settingsPage + "Users-Groups-Settings.extension",
	"password":      settingsPage + "Touch-ID-Settings.extension",
	"remote":        settingsPage + "Sharing-Settings.extension",
	"date":          settingsPage + "Date-Time-Settings.extension",
	"language":      settingsPage + "Localization-Settings.extension",
	"about":         settingsPage + "SystemProfiler.AboutExtension",
	"tasks":         systemTools + "Activity Monitor.app",
	"disks":         systemTools + "Disk Utility.app",
	"devices":       systemTools + "System Information.app",
	"logs":          systemTools + "Console.app",
}

func hasPlace(name string) bool { return placeTargets[name] != "" }

func openPlace(name string) error {
	if text, err := exec.Command("open", placeTargets[name]).CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(text)+" "+err.Error()))
	}
	return nil
}
