//go:build linux

package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// english runs a program whose words sef reads, so a translated system works too.
func english(ctx context.Context, name string, args ...string) (string, error) {
	return output(ctx, "env", append([]string{"LC_ALL=C", name}, args...)...)
}

// readText is what a small system file says, or nothing if it isn't there.
func readText(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(strings.Trim(string(data), "\x00"))
}

// osRelease is what this Linux calls itself, such as ID=ubuntu.
func osRelease() map[string]string { return parseSettings(readText("/etc/os-release")) }

// parseSettings reads lines such as NAME="Ubuntu".
func parseSettings(text string) map[string]string {
	settings := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(key, "#") {
			settings[key] = strings.Trim(value, `"'`)
		}
	}
	return settings
}

// asAdmin runs a program with the rights to change the system. sudo asks for the password
// on the terminal itself.
func asAdmin(ctx context.Context, args ...string) error {
	if os.Geteuid() != 0 {
		if _, err := exec.LookPath("sudo"); err != nil {
			return fmt.Errorf("this needs an administrator, and sudo isn't installed. Try again as root")
		}
		args = append([]string{"sudo", "-p", "Password: "}, args...)
	}
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.Stdin = os.Stdin
	if text, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	return nil
}

// computerName is the maker and model. Small boards such as a Raspberry Pi keep it elsewhere.
func computerName() (maker, model string) {
	const dmi = "/sys/class/dmi/id/"
	maker, model = realValue(readText(dmi+"sys_vendor")), realValue(readText(dmi+"product_name"))
	// Lenovo puts a code there, and the name that people know in the version.
	if version := realValue(readText(dmi + "product_version")); strings.EqualFold(maker, "lenovo") && version != "" {
		model = version
	}
	if model == "" {
		model = readText("/proc/device-tree/model")
	}
	return maker, model
}

func fullName(maker, model string) string {
	if strings.HasPrefix(strings.ToLower(model), strings.ToLower(maker)) {
		return model
	}
	return strings.TrimSpace(maker + " " + model)
}

// desktopEntry is the part of an app's .desktop file that sef reads.
type desktopEntry struct {
	file     string
	settings map[string]string
}

func (d desktopEntry) name() string {
	if name := d.settings["Name"]; name != "" {
		return name
	}
	return strings.TrimSuffix(filepath.Base(d.file), ".desktop")
}

func readDesktopEntry(file string) (desktopEntry, error) {
	data, err := os.ReadFile(file)
	return desktopEntry{file, parseSettings(mainSection(string(data)))}, err
}

// mainSection leaves out the sections after [Desktop Entry], which describe extra actions.
func mainSection(text string) string {
	_, text, _ = strings.Cut(text, "[Desktop Entry]")
	section, _, _ := strings.Cut(text, "\n[")
	return section
}

// appFolders are where apps put their .desktop files.
func appFolders() []string {
	dirs := []string{"/usr/share/applications", "/usr/local/share/applications", "/var/lib/flatpak/exports/share/applications",
		"/var/lib/snapd/desktop/applications"}
	if data := dataDir(); data != "" {
		dirs = append(dirs, filepath.Join(data, "applications"), filepath.Join(data, "flatpak/exports/share/applications"))
	}
	return dirs
}

func dataDir() string {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local/share")
}
