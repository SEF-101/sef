package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const removeCovers = "On a Mac, apps from Homebrew are removed by Homebrew, and others go to the Trash. Apps\n" +
	"that come with macOS aren't listed."

func findRemovable(ctx context.Context) ([]removable, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var casks map[string]string
	var tools []string
	if brew, err := findBrew(); err == nil {
		text, err := output(ctx, brew, "info", "--json=v2", "--installed", "--cask")
		if err != nil {
			return nil, fmt.Errorf("couldn't ask Homebrew what is installed: %w", err)
		}
		if casks, err = parseCaskApps(text); err != nil {
			return nil, err
		}
		if text, err = output(ctx, brew, "list", "--formula", "-1"); err != nil {
			return nil, fmt.Errorf("couldn't ask Homebrew what is installed: %w", err)
		}
		tools = strings.Fields(text)
	}
	var apps []removable
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		// Some apps come in a folder of their own.
		for _, pattern := range []string{"*.app", "*/*.app"} {
			found, _ := filepath.Glob(filepath.Join(dir, pattern))
			for _, path := range found {
				name := strings.TrimSuffix(filepath.Base(path), ".app")
				inside := filepath.Dir(path)
				if name == "Safari" || strings.Contains(strings.ToLower(name), "uninstall") || strings.HasSuffix(inside, ".app") || inside == "/Applications/Utilities" {
					continue
				}
				app := removable{name: name, kind: "app", path: path}
				if cask := casks[name]; cask != "" && dir == "/Applications" {
					app.kind, app.id = "cask", cask
				}
				apps = append(apps, app)
			}
		}
	}
	// Of the tools, only the ones that sef setup installs. The rest are often parts of others.
	for _, app := range availableApps() {
		if app.command != "" && slices.Contains(tools, app.brew) {
			apps = append(apps, removable{name: app.name, kind: "formula", id: app.brew})
		}
	}
	return apps, nil
}

// parseCaskApps finds which app each of Homebrew's packages installed.
func parseCaskApps(text string) (map[string]string, error) {
	var data struct {
		Casks []struct {
			Token     string
			Artifacts []map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, err
	}
	casks := map[string]string{}
	for _, cask := range data.Casks {
		// Ones with an installer of their own don't say which app it makes.
		for _, app := range setupApps {
			if app.brew == cask.Token && app.bundle != "" {
				casks[app.bundle] = cask.Token
			}
		}
		for _, artifact := range cask.Artifacts {
			var parts []any
			json.Unmarshal(artifact["app"], &parts)
			for _, part := range parts {
				name, _ := part.(string)
				if renamed, ok := part.(map[string]any); ok {
					name, _ = renamed["target"].(string)
				}
				if name = strings.TrimSuffix(filepath.Base(name), ".app"); name != "." {
					casks[name] = cask.Token
				}
			}
		}
	}
	return casks, nil
}

func removeApp(ctx context.Context, app removable) error {
	if app.path != "" {
		running, err := output(ctx, "ps", "-Axo", "comm=")
		if err != nil {
			return err
		}
		if strings.Contains("\n"+running, "\n"+app.path+"/Contents/MacOS/") {
			return errors.New("it's open. Quit it, then try again")
		}
	}
	if app.kind != "app" {
		brew, err := findBrew()
		if err != nil {
			return err
		}
		c := exec.CommandContext(ctx, brew, "uninstall", "--"+app.kind, app.id)
		c.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_AUTOREMOVE=1")
		c.Stdin = os.Stdin // password questions go straight to the terminal
		if text, err := c.CombinedOutput(); err != nil {
			return errors.New(lastLines(string(text)+"\n"+err.Error(), 3))
		}
		return nil
	}
	if moveToTrash(ctx, app.path) == nil {
		return nil
	}
	// Apps from the App Store belong to the system. Finder can ask for the password.
	text, err := exec.CommandContext(ctx, "osascript", "-e", "on run argv", "-e",
		`tell application "Finder" to delete (POSIX file (item 1 of argv) as alias)`, "-e", "end run", app.path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("couldn't move it to the Trash. Try dragging it there in Finder: %s", lastLines(string(text), 1))
	}
	return nil
}

func appLeftovers(ctx context.Context, app removable) []string {
	home, err := os.UserHomeDir()
	if err != nil || app.path == "" {
		return nil
	}
	id, _ := output(ctx, "plutil", "-extract", "CFBundleIdentifier", "raw", filepath.Join(app.path, "Contents/Info.plist"))
	return macLeftovers(home, strings.TrimSpace(id), app.name)
}

// macLeftovers finds what an app keeps in the Library folder. Only exact names count, so
// nothing of another app's is taken for this one's.
func macLeftovers(home, id, name string) []string {
	if !strings.Contains(id, ".") {
		id = "" // not a real one
	}
	var found []string
	for _, folder := range []string{"Application Support", "Application Scripts", "Caches", "Containers", "Cookies", "Group Containers",
		"HTTPStorages", "LaunchAgents", "Logs", "Preferences", "Saved Application State", "WebKit"} {
		dir := filepath.Join(home, "Library", folder)
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			base := entry.Name()
			for _, ext := range []string{".plist", ".savedState", ".binarycookies"} {
				base = strings.TrimSuffix(base, ext)
			}
			byName := slices.Contains([]string{"Application Support", "Caches", "Logs"}, folder) && strings.EqualFold(base, name)
			byID := id != "" && (strings.EqualFold(base, id) ||
				folder == "Group Containers" && strings.HasSuffix(strings.ToLower(base), "."+strings.ToLower(id)) ||
				folder == "LaunchAgents" && strings.HasPrefix(strings.ToLower(base), strings.ToLower(id)+"."))
			if byName || byID {
				found = append(found, filepath.Join(dir, entry.Name()))
			}
			// Makers with several apps have a folder with one for each, such as Google/Chrome.
			maker, rest, several := strings.Cut(name, " ")
			if several && (folder == "Application Support" || folder == "Caches") && strings.EqualFold(base, maker) {
				if path := filepath.Join(dir, entry.Name(), rest); isFolder(path) {
					found = append(found, path)
				}
			}
		}
	}
	return found
}
