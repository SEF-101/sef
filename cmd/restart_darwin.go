package cmd

import "syscall"

func restartWays() []restartWay {
	// GOARCH would be wrong for an Intel copy of sef on an Apple chip.
	apple, _ := syscall.SysctlUint32("hw.optional.arm64")
	return macRestartWays(apple == 1)
}

// macRestartWays ask apps to close first, so they can offer to save. A Mac with an Apple
// chip only shows its startup options when someone holds the power button.
func macRestartWays(appleChip bool) []restartWay {
	normal := restartWay{name: "normal", about: "A plain restart", ask: "Restart now?"}
	bios := restartWay{name: "bios", about: "Startup options (Macs have no BIOS)", words: []string{"uefi", "firmware", "startup"}}
	safe := restartWay{name: "safe", about: "Safe mode, with only what macOS needs", words: []string{"safemode", "safe-mode"}}
	recovery := restartWay{name: "recovery", about: "Recovery, to repair or reinstall macOS", words: []string{"recover", "repair"}}
	off := func(w restartWay) restartWay {
		w.ask = "Shut down now?"
		return running(w, "osascript", "-e", `tell application "System Events" to shut down`)
	}
	on := func(w restartWay) restartWay {
		w.ask = "Restart now?"
		return running(w, "osascript", "-e", `tell application "System Events" to restart`)
	}
	if !appleChip {
		bios.steps = []string{"As soon as it restarts, hold Option until you see the disks to start from."}
		safe.steps = []string{"As soon as it restarts, hold Shift until you see the sign-in window."}
		recovery.steps = []string{"As soon as it restarts, hold Command and R until you see the Apple logo."}
		return []restartWay{on(normal), on(bios), on(safe), on(recovery)}
	}
	hold := []string{"Let it shut down, and wait until the screen has been black for 10 seconds.",
		`Hold the power button until it says "Loading startup options", then let go.`}
	bios.steps = hold
	safe.steps = append(hold[:2:2], "Click your disk, hold Shift, and click Continue in Safe Mode.")
	recovery.steps = append(hold[:2:2], "Click Options, then Continue.")
	return []restartWay{on(normal), off(bios), off(safe), off(recovery)}
}
