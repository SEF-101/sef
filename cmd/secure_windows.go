package cmd

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os/exec"
	"strings"
	"unicode/utf16"
)

const adminNote = "Windows may ask you to allow this."

// secureFixFor leaves encryption to the settings page, because it comes with a recovery
// key that the person has to keep.
func secureFixFor(f finding, remote bool) (secureFix, bool) {
	const policy = "HKLM:/SOFTWARE/Microsoft/Windows/CurrentVersion/Policies/System"
	switch f.Name {
	case "Firewall":
		return secureFix{ask: "Turn on the firewall?", script: "Set-NetFirewallProfile -All -Enabled True"}, true
	case "Change prompts":
		return secureFix{ask: "Ask before programs change the computer? It needs a restart to take effect.",
			script: "Set-ItemProperty " + policy + " EnableLUA 1 -Type DWord; Set-ItemProperty " + policy + " ConsentPromptBehaviorAdmin 5 -Type DWord"}, true
	case "Screen lock":
		return secureFix{ask: "Ask for a password after sleep?",
			script: "powercfg /setacvalueindex SCHEME_CURRENT SUB_NONE CONSOLELOCK 1; powercfg /setdcvalueindex SCHEME_CURRENT SUB_NONE CONSOLELOCK 1; powercfg /setactive SCHEME_CURRENT"}, true
	case "Auto updates":
		return secureFix{ask: "Turn automatic updates back on?",
			script: "Set-Service wuauserv -StartupType Manual; $k = Get-Item HKLM:/SOFTWARE/Microsoft/WindowsUpdate/UX/Settings -ErrorAction SilentlyContinue; if ($k) { $k.GetValueNames() | Where-Object { $_ -like 'Pause*' } | ForEach-Object { Remove-ItemProperty $k.PSPath $_ } }"}, true
	case "Sign-in":
		const winlogon = "'HKLM:/SOFTWARE/Microsoft/Windows NT/CurrentVersion/Winlogon'"
		return secureFix{ask: "Stop it from signing in by itself? Make sure you know the password first.", careful: true,
			script: "Set-ItemProperty " + winlogon + " AutoAdminLogon '0'; Remove-ItemProperty " + winlogon + " DefaultPassword -ErrorAction SilentlyContinue"}, true
	case "Remote access":
		if remote {
			return secureFix{}, false
		}
		// The value reads "Remote Desktop and SSH turned on".
		what := strings.TrimSuffix(f.Value, " turned on")
		var lines []string
		if strings.Contains(what, "Remote Desktop") {
			lines = append(lines, "Set-ItemProperty 'HKLM:/SYSTEM/CurrentControlSet/Control/Terminal Server' fDenyTSConnections 1 -Type DWord")
		}
		if strings.Contains(what, "SSH") {
			lines = append(lines, "Set-Service sshd -StartupType Disabled; Stop-Service sshd -Force")
		}
		return secureFix{ask: "Turn off " + what + "? Nobody will be able to get in that way.", careful: true, script: strings.Join(lines, "\n")}, true
	}
	page := map[string]string{
		"System":          "ms-settings:windowsupdate",
		"Disk encryption": "ms-settings:deviceencryption",
		"Antivirus":       "windowsdefender://threat",
		"Remote apps":     "ms-settings:appsfeatures",
	}[f.Name]
	return secureFix{page: page}, page != "" && !remote
}

// runAsAdmin asks Windows once for all the scripts together. One that fails doesn't
// stop the others, and the checks afterwards show which ones worked.
func runAsAdmin(ctx context.Context, scripts []string) error {
	var all strings.Builder
	all.WriteString("$failed = 0\n")
	for _, script := range scripts {
		all.WriteString("try { $ErrorActionPreference = 'Stop'\n" + script + "\n} catch { $failed = 1; Write-Output $_.Exception.Message }\n")
	}
	all.WriteString("exit $failed\n")
	// Encoded, so nothing in it needs quoting on its way through two programs.
	var bytes []byte
	for _, unit := range utf16.Encode([]rune(all.String())) {
		bytes = binary.LittleEndian.AppendUint16(bytes, unit)
	}
	encoded := base64.StdEncoding.EncodeToString(bytes)
	c := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", `
$me = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
$run = '-NoProfile', '-NonInteractive', '-EncodedCommand', '`+encoded+`'
if ($me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { powershell $run; exit $LASTEXITCODE }
try { $p = Start-Process powershell -Verb RunAs -WindowStyle Hidden -Wait -PassThru -ArgumentList $run } catch { Write-Output $_.Exception.Message; exit 1 }
exit $p.ExitCode`)
	if text, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("some changes didn't work: %s", lastLines(string(text)+"\n"+err.Error(), 3))
	}
	return nil
}
