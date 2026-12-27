// Package config reads the personal settings that stay out of the repo.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config is the contents of config.json.
type Config struct {
	// ProjectDirs are folders that hold your projects. A leading ~ is your home folder.
	ProjectDirs []string `json:"project_dirs"`
	// StaleDays is how long a project must sit untouched before clean offers its node_modules.
	StaleDays int `json:"stale_days"`
	// Bundles are named lists of apps for setup.
	Bundles map[string][]string `json:"bundles,omitempty"`
	// Computers are the ones wake can turn on, by name.
	Computers map[string]Computer `json:"computers,omitempty"`
}

// Computer is another computer on the network.
type Computer struct {
	// Hardware is the address built into its network card, such as 3c:22:fb:01:02:03.
	Hardware string `json:"hardware"`
	// Address is where it answers on the network, if known.
	Address string `json:"address,omitempty"`
}

func defaults() Config {
	return Config{ProjectDirs: []string{}, StaleDays: 30}
}

// Path is where config.json lives: ~/.config/sef, or %AppData%\sef on Windows.
func Path() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "sef", "config.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sef", "config.json"), nil
}

// Load reads config.json, falling back to defaults when there is none.
func Load() (Config, error) {
	cfg := defaults()
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.StaleDays < 1 {
		return cfg, fmt.Errorf("%s: stale_days must be at least 1", path)
	}
	for i, dir := range cfg.ProjectDirs {
		dir, err = expandHome(dir)
		if err != nil {
			return cfg, err
		}
		if !filepath.IsAbs(dir) {
			return cfg, fmt.Errorf("%s: project_dirs entry %q must be a full path or start with ~/", path, dir)
		}
		cfg.ProjectDirs[i] = dir
	}
	return cfg, nil
}

// Create writes a starter config.json, leaving an existing one alone.
func Create() (path string, created bool, err error) {
	path, err = Path()
	if err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return path, false, err
	}
	data, err := json.MarshalIndent(defaults(), "", "  ")
	if err != nil {
		return path, false, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return path, false, nil
	}
	if err != nil {
		return path, false, err
	}
	_, err = file.Write(append(data, '\n'))
	return path, true, errors.Join(err, file.Close())
}

// SaveBundle adds or replaces a named list of apps. No apps removes it.
func SaveBundle(name string, apps []string) error {
	return saveIn("bundles", name, apps, len(apps) == 0)
}

// SaveComputer adds or replaces a computer.
func SaveComputer(name string, computer Computer) error {
	return saveIn("computers", name, computer, false)
}

// ForgetComputer removes a computer.
func ForgetComputer(name string) error {
	return saveIn("computers", name, Computer{}, true)
}

// saveIn changes one named thing in a part of the settings. Everything else in the file
// stays as it was written.
func saveIn[T any](part, name string, value T, remove bool) error {
	path, _, err := Create()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	settings, named := map[string]json.RawMessage{}, map[string]T{}
	if err := json.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if saved, ok := settings[part]; ok {
		if err := json.Unmarshal(saved, &named); err != nil {
			return fmt.Errorf("%s: %s: %w", path, part, err)
		}
	}
	if named == nil { // the file says null
		named = map[string]T{}
	}
	if remove {
		delete(named, name)
	} else {
		named[name] = value
	}
	if settings[part], err = json.Marshal(named); err != nil {
		return err
	}
	if data, err = json.MarshalIndent(settings, "", "  "); err != nil {
		return err
	}
	// Write a new file and swap it in, so a crash can't leave half of the settings.
	next, err := os.CreateTemp(filepath.Dir(path), "config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(next.Name())
	_, err = next.Write(append(data, '\n'))
	if err = errors.Join(err, next.Close()); err != nil {
		return err
	}
	// Follow a link, for people who keep their settings in a synced folder.
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return err
	}
	return os.Rename(next.Name(), path)
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, path[1:]), nil
}
