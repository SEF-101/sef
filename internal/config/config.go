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

// SaveBundle adds or replaces a named list of apps. No apps removes it. Everything
// else in the file stays as it was written.
func SaveBundle(name string, apps []string) error {
	path, _, err := Create()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	settings, bundles := map[string]json.RawMessage{}, map[string][]string{}
	if err := json.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if saved, ok := settings["bundles"]; ok {
		if err := json.Unmarshal(saved, &bundles); err != nil {
			return fmt.Errorf("%s: bundles: %w", path, err)
		}
	}
	if bundles == nil { // the file says null
		bundles = map[string][]string{}
	}
	if len(apps) == 0 {
		delete(bundles, name)
	} else {
		bundles[name] = apps
	}
	if settings["bundles"], err = json.Marshal(bundles); err != nil {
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
