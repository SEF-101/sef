package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func keepAwake(screen bool) (release func(), err error) {
	// This waits for sef to end, however that happens.
	wait := []string{"tail", fmt.Sprintf("--pid=%d", os.Getpid()), "-f", "/dev/null"}
	if _, err := exec.LookPath("systemd-inhibit"); err != nil {
		return nil, errors.New("this needs systemd, which this Linux doesn't use")
	}
	release, err = startHelper("systemd-inhibit", append([]string{"--what=sleep:idle", "--who=sef", "--why=sef awake"}, wait...)...)
	if err != nil {
		return nil, fmt.Errorf("Linux didn't allow it. It works when you're signed in at the computer itself: %w", err)
	}
	if !screen {
		return release, nil
	}
	// The screen belongs to the desktop, so it has to be asked separately.
	screenOff, err := startHelper("gnome-session-inhibit", append([]string{"--inhibit", "idle", "--reason", "sef awake"}, wait...)...)
	if err != nil {
		release()
		return nil, errors.New("--screen only works on the GNOME desktop. Without it, the computer still stays awake")
	}
	return func() { screenOff(); release() }, nil
}
