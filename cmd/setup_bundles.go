package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/config"
)

var bundleName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// saveBundle keeps apps under a name, from the checklist when none are named.
func saveBundle(ctx context.Context, out io.Writer, apps []setupApp, name string, args []string) error {
	name = strings.ToLower(name)
	if !bundleName.MatchString(name) {
		return errors.New("a bundle's name can only have letters, numbers, - and _")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	var picked []setupApp
	if len(args) > 0 {
		// Apps that only exist on the other system are fine here.
		picked, err = lookUpApps(args)
	} else {
		// Installed apps can be ticked too: the bundle is for other computers.
		picked, err = pickApps(ctx, apps, nil, "save")
	}
	if err != nil {
		return err
	}
	if len(picked) == 0 {
		return errors.New("no apps were picked, so nothing was saved")
	}
	if err := config.SaveBundle(name, appIDs(picked)); err != nil {
		return err
	}
	word := "Saved"
	if old, ok := cfg.Bundles[name]; ok {
		word = "Replaced"
		fmt.Fprintf(out, "%s used to be: %s\n", name, strings.Join(old, " "))
	}
	fmt.Fprintf(out, "%s %s: %s.\nInstall it with: sef setup --bundle %s\n", word, name, appNames(picked), name)
	printElsewhere(out, picked)
	return nil
}

func forgetBundle(out io.Writer, name string) error {
	apps, name, err := findBundle(name)
	if err != nil {
		return err
	}
	if err := config.SaveBundle(name, nil); err != nil {
		return err
	}
	fmt.Fprintf(out, "Deleted %s. To bring it back: sef setup --save %s %s\n", name, name, strings.Join(apps, " "))
	return nil
}

func printBundles(out io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if len(cfg.Bundles) == 0 {
		fmt.Fprintln(out, "No bundles yet. Make one with: sef setup --save office")
		return nil
	}
	for i, name := range slices.Sorted(maps.Keys(cfg.Bundles)) {
		if i > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "%s\n  %s\n", name, strings.Join(cfg.Bundles[name], " "))
	}
	fmt.Fprintln(out, "\nTo install one: sef setup --bundle", slices.Min(slices.Collect(maps.Keys(cfg.Bundles))))
	return nil
}

// bundleApps finds a bundle's apps for this computer, and says which it has to skip.
func bundleApps(out io.Writer, name string) ([]setupApp, error) {
	ids, name, err := findBundle(name)
	if err != nil {
		return nil, err
	}
	apps, err := lookUpApps(ids)
	if err != nil {
		return nil, fmt.Errorf("bundle %s: %w", name, err)
	}
	return slices.DeleteFunc(apps, func(app setupApp) bool {
		if packageName(app) != "" {
			return false
		}
		fmt.Fprintf(out, "Skipping %s, which isn't available for this kind of computer.\n", app.name)
		return true
	}), nil
}

func findBundle(name string) (apps []string, found string, err error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, "", err
	}
	for saved, apps := range cfg.Bundles {
		if strings.EqualFold(saved, name) {
			return apps, saved, nil
		}
	}
	return nil, "", fmt.Errorf("there's no bundle called %q. See yours with: sef setup --bundles", name)
}

// printElsewhere gives a command that works on computers without the bundle.
func printElsewhere(out io.Writer, apps []setupApp) {
	fmt.Fprintf(out, "For the same apps on another computer: sef setup %s\n", strings.Join(appIDs(apps), " "))
}

func appIDs(apps []setupApp) []string {
	var ids []string
	for _, app := range apps {
		ids = append(ids, app.id)
	}
	return ids
}
