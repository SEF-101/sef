package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
)

func packageName(app setupApp) string { return app.linux }

// linuxCommands are for apps whose program isn't called what sef or Homebrew calls them.
// They notice copies that came from somewhere else.
var linuxCommands = map[string]string{"vscode": "code", "signal": "signal-desktop", "telegram": "telegram-desktop",
	"dropbox": "dropbox", "bambu": "bambu-studio", "prism": "prismlauncher", "edge": "microsoft-edge-stable", "chrome": "google-chrome-stable"}

func installedApps(ctx context.Context, apps []setupApp) (map[string]bool, error) {
	installed := map[string]bool{}
	if _, err := exec.LookPath("flatpak"); err == nil {
		text, err := output(ctx, "flatpak", "list", "--app", "--columns=application")
		if err != nil {
			return nil, fmt.Errorf("couldn't ask Flatpak what is installed: %w", err)
		}
		for _, id := range strings.Fields(text) {
			installed[id] = true
		}
	}
	args := []string{"--show", "--showformat", "${Package} ${db:Status-Status}\n"}
	for _, app := range apps {
		if app.linux != "" && !onFlathub(app.linux) {
			args = append(args, app.linux)
			if extra := aptExtras[app.linux]; extra != "" {
				args = append(args, extra)
			}
		}
	}
	// It exits with an error when it doesn't know one of them.
	text, _ := output(ctx, "dpkg-query", args...)
	for _, line := range strings.Split(text, "\n") {
		if name, ok := strings.CutSuffix(line, " installed"); ok {
			installed[name] = true
		}
	}
	has := map[string]bool{}
	for _, app := range apps {
		has[app.id] = installed[app.linux] && (installed[aptExtras[app.linux]] || aptExtra(ctx, app.linux) == "")
		for _, name := range []string{app.id, app.brew, app.command, linuxCommands[app.id]} {
			if _, err := exec.LookPath(name); name != "" && err == nil {
				has[app.id] = true
			}
		}
	}
	return has, ctx.Err()
}

func prepareInstaller(_ context.Context, _ io.Reader, out io.Writer, _ bool) error {
	fmt.Fprint(out, "This may ask for your password. Big apps can take a few minutes.\n"+
		"If a new app isn't in your menu afterwards, log out and back in.\n\n")
	return nil
}

// refreshApt gets apt's list of packages once. Installing from an old one fails.
var refreshApt = sync.OnceValue(func() error { return asAdmin(context.Background(), "apt-get", "update") })

// aptOptions keep settings files that someone changed, and wait when the system is busy
// installing something by itself.
var aptOptions = []string{"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "-o", "DPkg::Lock::Timeout=300"}

func aptInstall(ctx context.Context, args ...string) error {
	if _, err := exec.LookPath("apt-get"); err != nil {
		return errOnlyApt
	}
	if err := refreshApt(); err != nil {
		return err
	}
	return aptChange(ctx, append([]string{"install"}, args...)...)
}

// aptExtras are parts that a package needs to be useful, and that newer versions of
// Ubuntu and Debian split off. Without this one, HEIC support can't open HEIC photos.
var aptExtras = map[string]string{"libheif-examples": "libheif-plugin-libde265"}

// aptExtra is the part that goes with a package, if this system has it separately.
func aptExtra(ctx context.Context, name string) string {
	extra := aptExtras[name]
	if extra == "" {
		return ""
	}
	if text, err := output(ctx, "apt-cache", "show", extra); err != nil || text == "" {
		return ""
	}
	return extra
}

func aptChange(ctx context.Context, args ...string) error {
	command := append([]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "--yes"}, aptOptions...)
	return asAdmin(ctx, append(command, args...)...)
}

func installApp(ctx context.Context, app setupApp) error {
	if !onFlathub(app.linux) {
		if err := aptInstall(ctx, app.linux); err != nil {
			return err
		}
		if extra := aptExtra(ctx, app.linux); extra != "" {
			return aptInstall(ctx, extra)
		}
		return nil
	}
	if _, err := exec.LookPath("flatpak"); err != nil {
		if err := aptInstall(ctx, "flatpak"); err != nil {
			return fmt.Errorf("couldn't install Flatpak, which this app needs: %w", err)
		}
	}
	// Only for this person, which needs no password.
	for _, args := range [][]string{
		{"remote-add", "--user", "--if-not-exists", "flathub", "https://dl.flathub.org/repo/flathub.flatpakrepo"},
		{"install", "--user", "--noninteractive", "--assumeyes", "flathub", app.linux},
	} {
		if text, err := exec.CommandContext(ctx, "flatpak", args...).CombinedOutput(); err != nil {
			return errors.New(lastLines(string(text)+"\n"+err.Error(), 3))
		}
	}
	return nil
}
