package cmd

import "testing"

func TestIsKnownApp(t *testing.T) {
	known := []setupApp{{id: "firefox", name: "Firefox", bundle: "Firefox"}, {id: "zoom", name: "Zoom", bundle: "zoom.us"}}
	for name, want := range map[string]bool{"Mozilla Firefox (x64 en-US)": true, "zoom.us": true, "Zoom": true, "Zoomer": false, "Wizard101": false} {
		if got := isKnownApp(name, known); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
