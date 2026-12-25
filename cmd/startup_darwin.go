package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	startupSettings = "System Settings > General > Login Items & Extensions"
	startupNote     = "Some apps also start helpers that only show in " + startupSettings + "."
)

func startupItems(ctx context.Context) ([]startupItem, error) {
	agents, agentsErr := backgroundItems(ctx)
	apps, appsErr := loginItems(ctx)
	return append(apps, agents...), errors.Join(appsErr, agentsErr)
}

// systemEvents runs JavaScript in run(argv), with se as System Events.
func systemEvents(ctx context.Context, body string, args ...string) (string, error) {
	script := "function run(argv) { const se = Application('System Events'); " + body + " }"
	text, err := output(ctx, "osascript", append([]string{"-l", "JavaScript", "-e", script}, args...)...)
	if err != nil {
		return "", errors.New("couldn't use the login items list. Allow your terminal to control System Events in " +
			"System Settings > Privacy & Security > Automation, then try again")
	}
	return text, nil
}

// loginItems are the apps that open at login.
func loginItems(ctx context.Context) ([]startupItem, error) {
	// An item whose app was deleted has no path.
	text, err := systemEvents(ctx, `return JSON.stringify(se.loginItems().map(i => {
		let path = ''; try { path = i.path() || '' } catch {}
		return { name: i.name(), path }
	}))`)
	if err != nil {
		return nil, err
	}
	var list []struct{ Name, Path string }
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		return nil, err
	}
	var items []startupItem
	for _, app := range list {
		item := loginItem(app.Name, app.Path)
		item.on = true
		items = append(items, item)
	}
	return items, nil
}

func loginItem(name, path string) startupItem {
	item := startupItem{name: name, id: path, detail: path}
	if path == "" {
		item.id, item.detail = name, "its app is missing"
	}
	item.set = func(ctx context.Context, on bool) error {
		var err error
		if on {
			_, err = systemEvents(ctx, "se.loginItems.push(se.LoginItem({ path: argv[0], hidden: false }))", path)
		} else {
			_, err = systemEvents(ctx, "se.loginItems.byName(argv[0]).delete()", name)
		}
		return err
	}
	return item
}

// startupApp finds an installed app that could be added to the login items.
func startupApp(name string) (startupItem, bool) {
	name = strings.TrimSuffix(name, ".app")
	paths := []string{name + ".app"}
	if !filepath.IsAbs(name) {
		paths = []string{filepath.Join("/Applications", name+".app")}
		if home, err := os.UserHomeDir(); err == nil {
			paths = append(paths, filepath.Join(home, "Applications", name+".app"))
		}
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return loginItem(strings.TrimSuffix(filepath.Base(path), ".app"), path), true
		}
	}
	return startupItem{}, false
}

// launchAgent is the part of a background program's settings file that sef reads.
type launchAgent struct {
	Label            string
	Program          string
	ProgramArguments []string
	RunAtLoad        bool
	KeepAlive        any // true, or the conditions for it
	Disabled         bool
}

// backgroundItems are programs that apps have set to run at login.
func backgroundItems(ctx context.Context) ([]startupItem, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, dir := range []string{filepath.Join(home, "Library/LaunchAgents"), "/Library/LaunchAgents"} {
		found, err := filepath.Glob(filepath.Join(dir, "*.plist"))
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		return nil, nil
	}
	domain := fmt.Sprintf("gui/%d/", os.Getuid())
	text, err := output(ctx, "launchctl", "print-disabled", strings.TrimSuffix(domain, "/"))
	if err != nil {
		return nil, fmt.Errorf("couldn't read which background items are off: %w", err)
	}
	switches := parseSwitches(text)

	var items []startupItem
	seen := map[string]bool{}
	for _, file := range files {
		text, err := output(ctx, "plutil", "-convert", "json", "-o", "-", file)
		if err != nil {
			continue // damaged, so the Mac can't start it either
		}
		var agent launchAgent
		if json.Unmarshal([]byte(text), &agent) != nil || agent.Label == "" || seen[agent.Label] {
			continue
		}
		// The rest only run on a schedule or when something asks for them.
		if !agent.RunAtLoad && (agent.KeepAlive == nil || agent.KeepAlive == false) {
			continue
		}
		seen[agent.Label] = true
		on, set := switches[agent.Label]
		if !set {
			on = !agent.Disabled
		}
		items = append(items, startupItem{
			name:   agentName(agent),
			id:     agent.Label,
			detail: "in the background, " + agent.Label,
			on:     on,
			set: func(ctx context.Context, on bool) error {
				action := "disable"
				if on {
					action = "enable"
				}
				_, err := output(ctx, "launchctl", action, domain+agent.Label)
				return err
			},
		})
	}
	return items, nil
}

// parseSwitches reads lines like "com.docker.helper" => enabled.
func parseSwitches(text string) map[string]bool {
	switches := map[string]bool{}
	for _, match := range regexp.MustCompile(`"([^"]+)" => (\w+)`).FindAllStringSubmatch(text, -1) {
		// Older versions of macOS say whether it is disabled: true or false.
		switches[match[1]] = match[2] == "enabled" || match[2] == "false"
	}
	return switches
}

// agentName is the app a background program belongs to, or else the program's own name.
func agentName(agent launchAgent) string {
	program := agent.Program
	if program == "" && len(agent.ProgramArguments) > 0 {
		program = agent.ProgramArguments[0]
	}
	for _, part := range strings.Split(program, "/") {
		if app, ok := strings.CutSuffix(part, ".app"); ok {
			return app
		}
	}
	if program == "" {
		return agent.Label
	}
	return filepath.Base(program)
}
