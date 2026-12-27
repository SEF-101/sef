package cmd

import "os"

func restartWays() []restartWay {
	_, err := os.Stat("/sys/firmware/efi")
	return linuxRestartWays(err == nil)
}

// linuxRestartWays leave recovery to the startup menu, because every kind of Linux names
// its choices there differently.
func linuxRestartWays(uefi bool) []restartWay {
	plain := func(w restartWay) restartWay {
		w.ask = "Restart now?"
		return running(w, "systemctl", "reboot")
	}
	bios := restartWay{name: "bios", about: "The BIOS (UEFI) setup screen", words: []string{"uefi", "firmware", "setup"}}
	if uefi {
		bios.ask = "Restart into the BIOS now?"
		bios = running(bios, "systemctl", "reboot", "--firmware-setup")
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
