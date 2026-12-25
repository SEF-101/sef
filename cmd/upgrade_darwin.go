package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const upgradeCovers = "On a Mac this covers apps that came from Homebrew, which is what sef setup uses. Apps\n" +
	"that update themselves, such as Chrome, are left to do that, and App Store apps update\n" +
	"in the App Store."

func findUpgrades(ctx context.Context) ([]upgrade, error) {
	brew, err := findBrew()
	if err != nil {
		return nil, fmt.Errorf("%w, so it has no apps to update. sef setup can install it", err)
	}
	if text, err := exec.CommandContext(ctx, brew, "update", "--quiet").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("couldn't look for updates: %s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	text, err := output(ctx, brew, "outdated", "--json=v2")
	if err != nil {
		return nil, fmt.Errorf("couldn't ask Homebrew what is outdated: %w", err)
	}
	asked, err := output(ctx, brew, "list", "--installed-on-request", "--formula", "-1")
	if err != nil {
		return nil, fmt.Errorf("couldn't ask Homebrew what is installed: %w", err)
	}
	return parseOutdated(text, strings.Fields(asked))
}

// parseOutdated lists apps, then tools the person asked for, then everything those
// brought along as a single entry.
func parseOutdated(text string, asked []string) ([]upgrade, error) {
	type item struct {
		Name      string
		Installed []string `json:"installed_versions"`
		Current   string   `json:"current_version"`
		Pinned    bool
	}
	var data struct{ Formulae, Casks []item }
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, name := range asked {
		wanted[name] = true
	}
	var found []upgrade
	add := func(i item, kind string) {
		// Some casks add a comma and a build number that nobody needs to see.
		from, _, _ := strings.Cut(strings.Join(i.Installed, " "), ",")
		to, _, _ := strings.Cut(i.Current, ",")
		found = append(found, upgrade{name: catalogName(i.Name), ids: []string{i.Name}, kind: kind, from: from, to: to})
	}
	for _, i := range data.Casks {
		add(i, "--cask")
	}
	parts := upgrade{kind: "--formula"}
	for _, i := range data.Formulae {
		switch {
		case i.Pinned: // the person chose to keep this version
		case wanted[i.Name]:
			add(i, "--formula")
		default:
			parts.ids = append(parts.ids, i.Name)
		}
	}
	if len(parts.ids) > 0 {
		parts.name, parts.from = "Shared parts", count(len(parts.ids), "piece")+" that your tools use"
		found = append(found, parts)
	}
	return found, nil
}

func installUpgrade(ctx context.Context, u upgrade) error {
	brew, err := findBrew()
	if err != nil {
		return err
	}
	c := exec.CommandContext(ctx, brew, append([]string{"upgrade", u.kind}, u.ids...)...)
	c.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_AUTO_UPDATE=1")
	c.Stdin = os.Stdin // password questions go straight to the terminal
	if text, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	return nil
}
