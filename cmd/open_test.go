package cmd

import (
	"bufio"
	"strings"
	"testing"
)

func TestFindPlace(t *testing.T) {
	for text, want := range map[string]string{"wifi": "wifi", "Wi-Fi": "wifi", "task manager": "tasks", "blue": "bluetooth", "disk u": "disks",
		"user": "users", "event viewer": "logs", "3": "", "s": "", "": "", "nonsense": ""} {
		p, err := findPlace(places, text)
		if p.name != want || (err == nil) != (want != "") {
			t.Errorf("%q gave %q, %v", text, p.name, err)
		}
	}
	// Asking for something that only other systems have should say so.
	if _, err := findPlace(places[:3], "regedit"); err == nil || !strings.Contains(err.Error(), "doesn't have a page for registry") {
		t.Error(err)
	}
}

func TestPlaceWordsAreClear(t *testing.T) {
	seen := map[string]string{}
	for _, p := range places {
		for _, word := range append([]string{p.name}, p.words...) {
			if other := seen[word]; other != "" {
				t.Errorf("%q is in both %s and %s", word, other, p.name)
			}
			seen[word] = p.name
		}
	}
}

func TestAskPlace(t *testing.T) {
	var out strings.Builder
	for answers, want := range map[string]string{"2\n": "wifi", "nope\nvpn\n": "vpn", "\n": "", "99\n": ""} {
		if p, ok := askPlace(bufio.NewReader(strings.NewReader(answers)), &out, places); p.name != want || ok != (want != "") {
			t.Errorf("%q gave %q", answers, p.name)
		}
	}
}
