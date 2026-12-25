package cmd

import (
	"slices"
	"strings"
	"testing"
)

func TestNamedApps(t *testing.T) {
	apps := []removable{{name: "Google Chrome", id: "chrome-id"}, {name: "Google Drive"}, {name: "Notes+"}, {name: "Chromatic", from: "Pat's Software"}}
	names := func(list []removable) string {
		var all []string
		for _, app := range list {
			all = append(all, app.name)
		}
		return strings.Join(all, ", ")
	}
	for _, test := range []struct{ ask, picked, unsure string }{
		{"google chrome", "Google Chrome", ""},
		{"chrome", "Google Chrome", ""}, // the name from sef setup
		{"google", "", "Google Chrome, Google Drive"},
		{"pat", "Chromatic", ""},
		{"notes", "Notes+", ""},
	} {
		picked, unsure, err := namedApps(apps, []string{test.ask})
		if err != nil || names(picked) != test.picked || names(unsure) != test.unsure {
			t.Errorf("%s: picked %q, unsure %q, %v", test.ask, names(picked), names(unsure), err)
		}
	}
	if _, _, err := namedApps(apps, []string{"nothing"}); err == nil {
		t.Error("found an app that isn't there")
	}
	if _, unsure, _ := namedApps(apps, nil); len(unsure) != len(apps) {
		t.Error("no names should offer everything")
	}
}

func TestWindowsFolders(t *testing.T) {
	for _, test := range []struct {
		title, publisher string
		want             []string
	}{
		{"7-Zip 24.09 (x64)", "Igor Pavlov", []string{"7-Zip", `Igor\7-Zip`}},
		{"Google Chrome", "Google LLC", []string{"Google Chrome", `Google\Chrome`}},
		{"Mozilla Firefox (x64 en-US)", "Mozilla", []string{"Mozilla Firefox", `Mozilla\Firefox`}},
		{"Zoom Workplace (64-bit)", "Zoom Communications, Inc.", []string{"Zoom Workplace", `Zoom\Workplace`}},
		{"Discord", "Discord Inc.", []string{"Discord"}},
		{"Google", "Google LLC", nil},
		{"Microsoft", "Microsoft Corporation", nil},
		{"..", "Someone", nil},
	} {
		if got := windowsFolders(test.title, test.publisher); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.title, got, test.want)
		}
	}
}
