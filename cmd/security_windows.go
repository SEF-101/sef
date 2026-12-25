package cmd

import (
	"context"
	"strings"
)

var securityChecks = []check{
	{"System", checkWindowsSettings},
	{"Disk encryption", checkBitLocker},
	{"Protection", checkProtection},
	{"Remote access", checkRemote},
}

// checkWindowsSettings covers what can be read from the registry in one go.
func checkWindowsSettings(ctx context.Context) ([]finding, error) {
	var s windowsSettings
	// powercfg is the only one that knows about sleep. Its words are translated, but
	// its last two numbers are always plugged in and on battery.
	err := powershell(ctx, `
function Read-Value($key, $name, $default) {
  $item = Get-Item $key -ErrorAction SilentlyContinue
  if ($item -and $null -ne $item.GetValue($name)) { $item.GetValue($name) } else { $default }
}
$os = Get-CimInstance Win32_OperatingSystem
$policy = 'HKLM:/SOFTWARE/Microsoft/Windows/CurrentVersion/Policies/System'
$until = Read-Value 'HKLM:/SOFTWARE/Microsoft/WindowsUpdate/UX/Settings' 'PauseUpdatesExpiryTime' ''
$paused = $false
if ($until) { try { $paused = [DateTimeOffset]::Parse($until, [Globalization.CultureInfo]::InvariantCulture) -gt [DateTimeOffset]::Now } catch { } }
$wake = @(powercfg /qh SCHEME_CURRENT SUB_NONE CONSOLELOCK | Select-String '0x[0-9a-f]{8}' | ForEach-Object { $_.Matches[0].Value })
@{ Name = $os.Caption; Build = [int]$os.BuildNumber; Server = $os.ProductType -ne 1
   AsksAdmin = (Read-Value $policy 'EnableLUA' 1) -ne 0 -and (Read-Value $policy 'ConsentPromptBehaviorAdmin' 5) -ne 0
   SignsInAlone = [string](Read-Value 'HKLM:/SOFTWARE/Microsoft/Windows NT/CurrentVersion/Winlogon' 'AutoAdminLogon' '0') -eq '1'
   NoWakeLock = $wake.Count -ge 2 -and $wake[-2..-1] -contains '0x00000000'
   NoUpdates = (Read-Value 'HKLM:/SOFTWARE/Policies/Microsoft/Windows/WindowsUpdate/AU' 'NoAutoUpdate' 0) -eq 1 -or (Get-Service wuauserv).StartType -eq 'Disabled'
   Paused = $paused } | ConvertTo-Json`, &s)
	if err != nil {
		return nil, err
	}
	return s.judge(), nil
}

func checkBitLocker(ctx context.Context) ([]finding, error) {
	var drive struct{ State *int }
	// The usual commands need an administrator, but Explorer tells anyone.
	err := powershell(ctx, `
$folder = (New-Object -ComObject Shell.Application).NameSpace($env:SystemDrive + '\')
@{ State = $folder.Self.ExtendedProperty('System.Volume.BitLockerProtection') } | ConvertTo-Json`, &drive)
	if err != nil {
		return nil, err
	}
	return []finding{judgeBitLocker(drive.State)}, nil
}

func checkProtection(ctx context.Context) ([]finding, error) {
	var p struct {
		Listed              bool
		Antivirus, Firewall []securityProduct
		Defender, Outdated  bool
		FirewallsOff        []string
	}
	// Windows Server keeps no list of products, so ask Defender itself there.
	err := powershell(ctx, `
$list = 'root/SecurityCenter2'
$virus = @(Get-CimInstance -Namespace $list AntiVirusProduct -ErrorAction SilentlyContinue)
$walls = @(Get-CimInstance -Namespace $list FirewallProduct -ErrorAction SilentlyContinue)
$defender = Get-MpComputerStatus -ErrorAction SilentlyContinue
@{ Listed = $virus.Count -gt 0
   Antivirus = @($virus | ForEach-Object { @{ Name = $_.displayName; State = [int]$_.productState } })
   Firewall = @($walls | ForEach-Object { @{ Name = $_.displayName; State = [int]$_.productState } })
   Defender = [bool]$defender.RealTimeProtectionEnabled; Outdated = $defender.AntivirusSignatureAge -gt 14
   FirewallsOff = @(Get-NetFirewallProfile -PolicyStore ActiveStore | Where-Object { [string]$_.Enabled -ne 'True' } | ForEach-Object { [string]$_.Name })
} | ConvertTo-Json -Depth 4`, &p)
	if err != nil {
		return nil, err
	}
	if !p.Listed {
		p.Antivirus = []securityProduct{{Name: "Microsoft Defender"}}
		if p.Defender {
			p.Antivirus[0].State |= productOn
		}
		if p.Outdated {
			p.Antivirus[0].State |= productOutdated
		}
	}
	return []finding{judgeAntivirus(p.Antivirus), judgeWindowsFirewall(p.FirewallsOff, p.Firewall)}, nil
}

func checkRemote(ctx context.Context) ([]finding, error) {
	var r struct {
		Desktop, SSH bool
		Programs     []string
	}
	err := powershell(ctx, `
$programs = foreach ($root in 'HKLM:/SOFTWARE', 'HKLM:/SOFTWARE/WOW6432Node', 'HKCU:/SOFTWARE') {
  Get-ItemProperty ($root + '/Microsoft/Windows/CurrentVersion/Uninstall/*') -ErrorAction SilentlyContinue | ForEach-Object { $_.DisplayName }
}
@{ Desktop = (Get-ItemProperty 'HKLM:/SYSTEM/CurrentControlSet/Control/Terminal Server').fDenyTSConnections -eq 0
   SSH = [string](Get-Service sshd -ErrorAction SilentlyContinue).Status -eq 'Running'
   Programs = @($programs | Where-Object { $_ } | ForEach-Object { [string]$_ }) } | ConvertTo-Json`, &r)
	if err != nil {
		return nil, err
	}
	var on []string
	where := "Settings > System > Remote Desktop"
	if r.Desktop {
		on = append(on, "Remote Desktop")
	}
	if r.SSH {
		on = append(on, "SSH")
		where = "Services, under OpenSSH SSH Server"
		if r.Desktop {
			where = "Settings > System > Remote Desktop, and in " + where
		}
	}
	return judgeRemote(on, remoteToolsIn(r.Programs), where), nil
}

// windowsSettings is what checkWindowsSettings reads.
type windowsSettings struct {
	Name                                                           string
	Build                                                          int
	Server, AsksAdmin, SignsInAlone, NoWakeLock, NoUpdates, Paused bool
}

func (s windowsSettings) judge() []finding {
	signIn := finding{Name: "Sign-in", Value: "Doesn't sign in by itself"}
	if s.SignsInAlone {
		signIn.Value, signIn.Status = "Signs in by itself, so anyone who turns it on gets in", warn
		signIn.Advice = "Turn off automatic sign-in. Press Windows+R, type netplwiz, and require a password."
	}
	lock := finding{Name: "Screen lock", Value: "Asks for a password after sleep"}
	if s.NoWakeLock {
		lock = judgeScreenLock(false, 0, "In Settings > Accounts > Sign-in options, require sign-in after sleep.")
		lock.Value = "Doesn't ask for a password after sleep"
	}
	admin := finding{Name: "Change prompts", Value: "Asks before programs change the computer"}
	if !s.AsksAdmin {
		admin.Value, admin.Status = "Programs can change the computer without asking", bad
		admin.Advice = "Search for User Account Control settings and move the slider back up."
	}
	updates := finding{Name: "Auto updates", Value: "Install by themselves"}
	switch {
	case s.NoUpdates:
		updates.Value, updates.Status = "Turned off", bad
		updates.Advice = "Turn Windows Update back on, or ask whoever manages this computer."
	case s.Paused:
		updates.Value, updates.Status = "Paused", warn
		updates.Advice = "Resume them in Settings > Windows Update."
	}
	return []finding{judgeWindowsVersion(s.Name, s.Build, s.Server), signIn, lock, admin, updates}
}

// judgeBitLocker takes Explorer's answer: 1 is on, 2 off, 3 encrypting, 4 decrypting,
// 5 paused, 6 locked, and 0 when the drive can't be encrypted.
func judgeBitLocker(state *int) finding {
	f := finding{Name: "Disk encryption", Value: "On"}
	const advice = "Turn it on in Settings > Privacy & security > Device encryption, or search for BitLocker. Keep the recovery key somewhere safe."
	if state == nil {
		f.Value, f.Status = "Windows doesn't say whether it's on", unknown
		return f
	}
	switch *state {
	case 1, 6:
	case 3:
		f.Value = "On and still encrypting"
	case 5:
		f.Value, f.Status, f.Advice = "Paused", warn, "Search for BitLocker and resume protection."
	default:
		f.Value, f.Status, f.Advice = "Off, so a thief could read the files on it", warn, advice
	}
	return f
}

// securityProduct is an antivirus or firewall as Windows Security lists it.
type securityProduct struct {
	Name  string
	State int
}

const (
	productOn       = 0x1000
	productOutdated = 0x10
)

func judgeAntivirus(products []securityProduct) finding {
	f := finding{Name: "Antivirus", Value: "Nothing is watching for viruses", Status: bad,
		Advice: "Turn it on in Windows Security > Virus & threat protection."}
	var on []string
	outdated := true
	for _, p := range products {
		if p.State&productOn != 0 {
			on = append(on, p.Name)
			outdated = outdated && p.State&productOutdated != 0
		}
	}
	if len(on) > 0 {
		f = finding{Name: "Antivirus", Value: strings.Join(on, " and ") + " is on"}
		if outdated {
			f.Value, f.Status = f.Value+", but out of date", warn
			f.Advice = "Open Windows Security > Virus & threat protection and check for updates."
		}
	}
	return f
}

func judgeWindowsFirewall(off []string, others []securityProduct) finding {
	for _, p := range others {
		if p.State&productOn != 0 {
			return finding{Name: "Firewall", Value: p.Name + " is on"}
		}
	}
	if len(off) == 0 {
		return finding{Name: "Firewall", Value: "On"}
	}
	return finding{Name: "Firewall", Value: "Off for " + strings.ToLower(strings.Join(off, ", ")) + " networks", Status: warn,
		Advice: "Turn it on in Windows Security > Firewall & network protection."}
}
