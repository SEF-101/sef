package cmd

import (
	"context"
	"slices"
)

var wipeChecks = []check{{"Disk encryption", checkWipeEncryption}}

func checkWipeEncryption(ctx context.Context) ([]finding, error) {
	for _, c := range securityChecks {
		if c.name == "Disk encryption" {
			return c.run(ctx)
		}
	}
	return nil, nil
}

func wipeSteps(found []finding) ([]wipeStep, eraseWay) {
	steps := slices.Clone(savingSteps)
	steps = append(steps, wipeStep{"Remove it from your Microsoft account", "On another device, go to account.microsoft.com/devices, pick this computer and remove it. That also turns off Find my device."})
	steps = append(steps, lastSteps...)
	what := "In Settings > System > Recovery, click Reset PC, then Remove everything. "
	if findingNamed(found, "Disk encryption").Status == good {
		what += "The disk is encrypted, so that's enough to keep your files from being recovered."
	} else {
		what += "This disk isn't encrypted, so open Change settings there and turn on Clean data. It takes hours, but keeps your files from being recovered."
	}
	return steps, eraseWay{what, "ms-settings:recovery"}
}
