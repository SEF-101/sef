package cmd

import (
	"strings"
	"testing"
)

func TestLinuxRestartWays(t *testing.T) {
	for _, uefi := range []bool{true, false} {
		for _, w := range linuxRestartWays(uefi) {
			// Only a computer with UEFI can go there by itself. The others need a key.
			byItself := w.name == "normal" || uefi && w.name == "bios"
			if (len(w.steps) == 0) != byItself || strings.Contains(w.shown, "--firmware-setup") != (uefi && w.name == "bios") {
				t.Errorf("uefi %v, %s: %q %s", uefi, w.name, w.steps, w.shown)
			}
		}
	}
}
