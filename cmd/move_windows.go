package cmd

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// windowsProgram is an entry in the list that Settings shows.
type windowsProgram struct{ title, key, publisher, location string }

func listPrograms() ([]windowsProgram, error) {
	const list = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	const list32 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`
	var programs []windowsProgram
	for _, place := range []struct {
		root registry.Key
		path string
	}{{registry.LOCAL_MACHINE, list}, {registry.LOCAL_MACHINE, list32}, {registry.CURRENT_USER, list}} {
		key, err := registry.OpenKey(place.root, place.path, registry.READ)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return programs, err
		}
		names, err := key.ReadSubKeyNames(-1)
		key.Close()
		if err != nil {
			return programs, err
		}
		for _, name := range names {
			app, err := registry.OpenKey(place.root, place.path+`\`+name, registry.READ)
			if err != nil {
				continue
			}
			p := windowsProgram{key: name}
			p.title, _, _ = app.GetStringValue("DisplayName")
			p.publisher, _, _ = app.GetStringValue("Publisher")
			p.location, _, _ = app.GetStringValue("InstallLocation")
			hidden, _, _ := app.GetIntegerValue("SystemComponent")
			parent, _, _ := app.GetStringValue("ParentKeyName") // updates to other apps
			app.Close()
			p.title = strings.TrimSpace(p.title)
			if p.title == "" || hidden == 1 || parent != "" || isPlumbing(p.title) {
				continue
			}
			programs = append(programs, p)
		}
	}
	return programs, nil
}

// otherApps are the ones that sef setup can't install, from the same list as Settings.
func otherApps(known []setupApp) ([]string, error) {
	programs, err := listPrograms()
	var others []string
	for _, p := range programs {
		if !isKnownApp(p.title, known) && !slices.Contains(others, p.title) {
			others = append(others, p.title)
		}
	}
	slices.SortFunc(others, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return others, err
}

// isPlumbing spots shared parts that apps bring along themselves.
func isPlumbing(name string) bool {
	return slices.ContainsFunc([]string{"Microsoft Visual C++", "Microsoft .NET", "Microsoft ASP.NET", "Microsoft Windows Desktop Runtime",
		"Microsoft Edge", "Microsoft Update Health", "Windows SDK", "Update for"}, func(start string) bool { return strings.HasPrefix(name, start) })
}
