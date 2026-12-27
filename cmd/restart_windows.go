package cmd

import "context"

// Windows can turn on safe mode by itself with bcdedit, but then it starts that way every
// time until someone turns it off, and a PIN doesn't work there. This way it's only once.
const bitlocker = "If it asks for a BitLocker key, sign in at aka.ms/myrecoverykey on another device."

func restartWays() []restartWay {
	bios := restartWay{name: "bios", about: "The BIOS (UEFI) setup screen", words: []string{"uefi", "firmware", "setup"},
		ask: "Restart into the BIOS now?", shown: "shutdown /r /fw /t 0",
		// The first try can fail with "environment option not found" on a computer that has it.
		run: func(ctx context.Context) error {
			return runAsAdmin(ctx, []string{"shutdown /r /fw /t 0; if ($LASTEXITCODE) { Start-Sleep 1; shutdown /r /fw /t 0 }; " +
				"if ($LASTEXITCODE) { throw 'Windows could not do it. Older computers need a key instead: often F2, F10 or Del as it starts.' }"})
		}}
	safe := restartWay{name: "safe", about: "Safe mode, with only what Windows needs", words: []string{"safemode", "safe-mode"},
		steps: []string{"On the blue screen, pick Troubleshoot, Advanced options, Startup Settings, then Restart. " + bitlocker,
			"When it lists the choices, press 4 for safe mode, or 5 for safe mode with internet.",
			"To leave safe mode, restart again."},
		ask: "Restart now?"}
	recovery := restartWay{name: "recovery", about: "Recovery, to repair or reset Windows", words: []string{"recover", "repair", "advanced"},
		steps: []string{"On the blue screen, pick Troubleshoot. " + bitlocker}, ask: "Restart into recovery now?"}
	return []restartWay{
		running(restartWay{name: "normal", about: "A plain restart", ask: "Restart now?"}, "shutdown", "/r", "/t", "0"),
		bios,
		running(safe, "shutdown", "/r", "/o", "/t", "0"),
		running(recovery, "shutdown", "/r", "/o", "/t", "0"),
	}
}
