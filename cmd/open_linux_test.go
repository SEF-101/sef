package cmd

import (
	"strings"
	"testing"
)

func TestGnomePages(t *testing.T) {
	now, before := strings.Fields("wifi network system privacy applications"), strings.Fields("wifi network user-accounts camera default-apps")
	for name, want := range map[string][2]string{"users": {"system users", "user-accounts"}, "camera": {"privacy camera", "camera"},
		"defaults": {"applications", "default-apps"}, "settings": {"", ""}} {
		for i, list := range [][]string{now, before} {
			if page, ok := gnomePage(name, list); !ok || page != want[i] {
				t.Errorf("%s gave %q, want %q", name, page, want[i])
			}
		}
	}
	if _, ok := gnomePage("bluetooth", now); ok {
		t.Error("offered a page this GNOME doesn't have")
	}
}
