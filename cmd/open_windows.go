package cmd

import (
	"fmt"
	"os/exec"
	"strings"
)

// placeTargets are pages of Settings and tools in the Windows folder.
var placeTargets = map[string]string{
	"settings":      "ms-settings:",
	"wifi":          "ms-settings:network-wifi",
	"network":       "ms-settings:network-status",
	"vpn":           "ms-settings:network-vpn",
	"bluetooth":     "ms-settings:bluetooth",
	"sound":         "ms-settings:sound",
	"display":       "ms-settings:display",
	"battery":       "ms-settings:powersleep", // the battery page is missing on desktops
	"keyboard":      "ms-settings:typing",
	"mouse":         "ms-settings:mousetouchpad",
	"trackpad":      "ms-settings:mousetouchpad",
	"printers":      "ms-settings:printers",
	"notifications": "ms-settings:notifications",
	"apps":          "ms-settings:appsfeatures",
	"defaults":      "ms-settings:defaultapps",
	"startup":       "ms-settings:startupapps",
	"storage":       "ms-settings:storagesense",
	"updates":       updatesPage,
	"privacy":       "ms-settings:privacy",
	"camera":        "ms-settings:privacy-webcam",
	"microphone":    "ms-settings:privacy-microphone",
	"security":      "windowsdefender:",
	"firewall":      "firewall.cpl",
	"users":         "ms-settings:otherusers",
	"password":      "ms-settings:signinoptions",
	"remote":        "ms-settings:remotedesktop",
	"date":          "ms-settings:dateandtime",
	"language":      "ms-settings:regionlanguage",
	"about":         "ms-settings:about",
	"tasks":         "taskmgr.exe",
	"disks":         "diskmgmt.msc",
	"devices":       "devmgmt.msc",
	"logs":          "eventvwr.msc",
	"services":      "services.msc",
	"schedule":      "taskschd.msc",
	"adapters":      "ncpa.cpl",
	"registry":      "regedit.exe",
}

func hasPlace(name string) bool { return placeTargets[name] != "" }

func openPlace(name string) error {
	// Nobody types these, so they need no quoting. Some tools ask for permission first,
	// and PowerShell says so when the person turns that down.
	text, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"try { Start-Process '"+placeTargets[name]+"' -ErrorAction Stop } catch { Write-Output $_.Exception.Message; exit 1 }").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(text)+" "+err.Error()))
	}
	return nil
}
