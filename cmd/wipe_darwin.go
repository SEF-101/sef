package cmd

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

var wipeChecks = []check{
	{"Disk encryption", checkWipeEncryption},
	{"Activation Lock", checkActivationLock},
	{"Backup", checkLastBackup},
	{"Erasing", checkErasing},
}

func checkWipeEncryption(ctx context.Context) ([]finding, error) {
	for _, c := range securityChecks {
		if c.name == "Disk encryption" {
			return c.run(ctx)
		}
	}
	return nil, nil
}

func checkActivationLock(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "system_profiler", "SPHardwareDataType", "-json")
	if err != nil {
		return nil, err
	}
	f := finding{Name: "Activation Lock", Value: "Off, so the next owner can use it"}
	switch {
	case strings.Contains(text, "activation_lock_enabled"):
		f.Status = bad
		f.Value = "On. Until you sign out of iCloud, nobody else can use this Mac, even erased"
	case !strings.Contains(text, "activation_lock_disabled"):
		return nil, nil // Macs from before 2018 don't have it
	}
	return []finding{f}, nil
}

func checkLastBackup(ctx context.Context) ([]finding, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second) // the disk may be asleep or far away
	defer cancel()
	text, _ := output(ctx, "tmutil", "latestbackup")
	return []finding{judgeBackup(text, time.Now())}, nil
}

// judgeBackup reads a path that ends in something like 2026-12-20-101112.backup.
func judgeBackup(path string, now time.Time) finding {
	f := finding{Name: "Backup", Status: warn, Value: "Couldn't find a Time Machine backup. If you back up another way, check that one"}
	dates := regexp.MustCompile(`\d{4}-\d{2}-\d{2}-\d{6}`).FindAllString(path, -1)
	if len(dates) == 0 {
		return f
	}
	when, err := time.ParseInLocation("2006-01-02-150405", slices.Max(dates), time.Local)
	if err != nil {
		return f
	}
	f.Value, f.Status = "Last Time Machine backup was "+daysAgo(when, now), good
	if now.Sub(when) > 2*24*time.Hour {
		f.Status, f.Advice = warn, "Back up once more before erasing."
	}
	return f
}

// checkErasing finds out whether this Mac has Erase All Content and Settings, which takes
// an Apple chip or a T2, both of which have a "bridge" system.
func checkErasing(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "system_profiler", "SPiBridgeDataType", "-json")
	if err != nil {
		return nil, err
	}
	if strings.Contains(text, "ibridge") {
		return []finding{{Name: "Erasing", Value: "Takes a few minutes in System Settings"}}, nil
	}
	return []finding{{Name: "Erasing", Value: "Needs macOS Recovery on this older Mac", Status: info}}, nil
}

func wipeSteps(found []finding) ([]wipeStep, eraseWay) {
	steps := slices.Clone(savingSteps)
	steps = append(steps, wipeStep{"Sign out of iCloud", "In System Settings, click your name, then Sign Out. This also turns off Find My and Activation Lock."},
		wipeStep{"Sign out of Messages and Music", "In Messages, use Settings > iMessage > Sign Out. In Music, use Account > Authorizations > Deauthorize This Computer."})
	steps = append(steps, lastSteps...)
	if findingNamed(found, "Erasing").Status == good {
		return steps, eraseWay{"In System Settings > General > Transfer or Reset, click Erase All Content and Settings. When it says hello, shut it down and leave the rest to the next owner.",
			settingsPage + "Transfer-Reset-Settings.extension"}
	}
	what := "Restart holding Command-R. In Disk Utility, erase Macintosh HD, then go back and choose Reinstall macOS. When it says welcome, shut it down."
	if findingNamed(found, "Disk encryption").Status != good {
		what = "Turn on FileVault first and let it finish, so what's erased can't be recovered. Then: " + what
	}
	return steps, eraseWay{what: what}
}
