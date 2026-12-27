package cmd

import (
	"context"
	"fmt"
	"os"
)

func restartWays() []restartWay {
	_, err := os.Stat("/sys/firmware/efi")
	return linuxRestartWays(err == nil)
}

// linuxRestartWays leave recovery to the startup menu, because every kind of Linux names
// its choices there differently.
func linuxRestartWays(uefi bool) []restartWay {
	plain := func(w restartWay) restartWay {
		w.ask = "Restart now?"
		w = running(w, "systemctl", "reboot")
		w.run = func(ctx context.Context) error {
			err := tryRestart(ctx, "systemctl", "reboot")
			if err == nil || os.Geteuid() == 0 {
				return err
			}
			// Linux only lets the person at the screen do it, and not while others are signed in.
			fmt.Println("Linux wants an administrator for this.")
			return tryRestart(ctx, "sudo", "systemctl", "reboot")
		}
		return w
	}
	bios := restartWay{name: "bios", about: "The BIOS (UEFI) setup screen", words: []string{"uefi", "firmware", "setup"}}
	if uefi {
		bios.ask = "Restart into the BIOS now?"
		// This always takes an administrator, and systemctl doesn't ask for the password.
		command := admin("systemctl", "reboot", "--firmware-setup")
		bios = running(bios, command[0], command[1:]...)
	} else {
		bios.steps = []string{"As soon as it restarts, tap the setup key. It's often F2, F10 or Del, and usually shows on the first screen."}
		bios = plain(bios)
	}
	menu := []string{"As soon as it restarts, tap Esc until you see the startup menu. On computers without UEFI, hold Shift instead.",
		"Pick Advanced options, then the first line that ends in (recovery mode)."}
	return []restartWay{
		plain(restartWay{name: "normal", about: "A plain restart"}),
		bios,
		plain(restartWay{name: "safe", about: "Recovery mode, which is Linux's safe mode", words: []string{"safemode", "safe-mode"}, steps: menu}),
		plain(restartWay{name: "recovery", about: "Recovery mode, to repair Linux", words: []string{"recover", "repair"}, steps: menu}),
	}
}
