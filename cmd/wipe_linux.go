package cmd

import "slices"

var wipeChecks = []check{{"Disk encryption", checkEncryption}}

func wipeSteps(found []finding) ([]wipeStep, eraseWay) {
	steps := slices.Clone(savingSteps)
	steps = append(steps, wipeStep{"Sign out of your accounts", "Sign out of browsers and cloud folders such as Dropbox or Nextcloud, and remove this computer from their lists of devices."})
	steps = append(steps, lastSteps...)
	what := "Start from a USB stick with a Linux installer, and choose the option that erases the disk. Stop once it's installed, and leave the rest to the next owner."
	if findingNamed(found, "Disk encryption").Status != good {
		what += " This disk isn't encrypted, so files could still be recovered after that. First look for Secure Erase in the computer's startup settings (often F2 or Del when it starts)."
	}
	return steps, eraseWay{what: what}
}
