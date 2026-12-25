package cmd

import (
	"testing"
	"time"
)

func TestReadingMacSecurity(t *testing.T) {
	check := func(name string, f finding, err error, want status) {
		t.Helper()
		if err != nil || f.Status != want {
			t.Errorf("%s: got %+v, %v", name, f, err)
		}
	}
	for text, want := range map[string]status{
		"FileVault is On.": good, "FileVault is Off.": warn,
		"FileVault is On.\nEncryption in progress: Percent completed = 12":  good,
		"FileVault is Off.\nDecryption in progress: Percent completed = 12": warn,
	} {
		f, err := judgeFileVault(text)
		check(text, f, err, want)
	}
	for text, want := range map[string]status{
		"Firewall is enabled. (State = 1)": good, "Firewall is disabled. (State = 0)": warn,
		"Firewall is blocking all non-essential incoming connections. (State = 2)": good,
	} {
		f, err := judgeFirewall(text)
		check(text, f, err, want)
	}
	const on, off = "System Integrity Protection status: enabled.", "System Integrity Protection status: disabled."
	f, err := judgeProtections("assessments enabled", on)
	check("both on", f, err, good)
	f, err = judgeProtections("assessments disabled", on)
	check("Gatekeeper off", f, err, bad)
	f, err = judgeProtections("assessments enabled", off)
	check("SIP off", f, err, bad)

	// Anything unexpected must not pass for safe.
	if _, err := judgeFileVault(""); err == nil {
		t.Error("no FileVault answer should be an error")
	}
	if _, err := judgeFirewall(""); err == nil {
		t.Error("no firewall answer should be an error")
	}
	if _, err := judgeProtections("", on); err == nil {
		t.Error("no Gatekeeper answer should be an error")
	}
	for text, want := range map[string]time.Duration{
		"x sysadminctl[1:2] screenLock delay is 300 seconds": 5 * time.Minute, "x screenLock delay is immediate": 0,
	} {
		if asks, after, err := parseScreenLock(text); !asks || after != want || err != nil {
			t.Errorf("%s: got %v, %v, %v", text, asks, after, err)
		}
	}
	if asks, _, err := parseScreenLock("x screenLock is off"); asks || err != nil {
		t.Errorf("off: got %v, %v", asks, err)
	}
	if _, _, err := parseScreenLock("?"); err == nil {
		t.Error("an unknown answer should be an error")
	}
}
