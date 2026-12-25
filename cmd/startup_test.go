package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestFindStartup(t *testing.T) {
	items := []startupItem{
		{name: "Google Drive", id: "/Applications/Google Drive.app"},
		{name: "Docker", id: "/Applications/Docker.app"},
		{name: "Docker", id: "com.docker.agent"},
		{name: "Docker Desktop", id: "user/Run/Docker Desktop"},
	}
	for name, want := range map[string]string{
		"google drive":     "/Applications/Google Drive.app",
		"goog":             "/Applications/Google Drive.app",
		"docker desktop":   "user/Run/Docker Desktop",
		"com.docker.agent": "com.docker.agent",
	} {
		if got, err := findStartup(items, name); err != nil || got.id != want {
			t.Errorf("%s found %q, %v; want %q", name, got.id, err, want)
		}
	}
	if _, err := findStartup(items, "docker"); err == nil || !strings.Contains(err.Error(), "com.docker.agent") {
		t.Errorf("two items with one name should list both, got %v", err)
	}
	if _, err := findStartup(items, "zoom"); !errors.Is(err, errNoStartupItem) {
		t.Errorf("got %v", err)
	}
}

func TestPrintStartup(t *testing.T) {
	var out strings.Builder
	printStartup(&out, []startupItem{{name: "Zoom", on: true}, {name: "Spotify"}, {name: "Dropbox", on: true}})
	text := out.String()
	on, off := strings.Index(text, "Opens at startup"), strings.Index(text, "Turned off")
	if !(on < strings.Index(text, "Dropbox") && strings.Index(text, "Dropbox") < strings.Index(text, "Zoom") &&
		strings.Index(text, "Zoom") < off && off < strings.Index(text, "Spotify")) {
		t.Errorf("wrong order:\n%s", text)
	}
	out.Reset()
	printStartup(&out, nil)
	mustContain(t, out.String(), "Nothing opens at startup")
}
