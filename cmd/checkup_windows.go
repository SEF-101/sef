package cmd

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var checkupChecks = []check{
	{"Computer", checkSystem},
	{"Disk", checkDisk},
	{"Personal files", checkPersonal},
	{"Startup", checkStartup},
	{"Battery", checkBattery},
	{"Running apps", checkProcesses},
	{"Crashes", checkCrashes},
	{"Updates", checkUpdates},
}

// checkSystem covers the computer, its last restart and its memory, which come together.
func checkSystem(ctx context.Context) ([]finding, error) {
	var s struct {
		Maker, Model, System    string
		UpSeconds               float64
		TotalMemory, FreeMemory int64
	}
	err := powershell(ctx, `
$os = Get-CimInstance Win32_OperatingSystem
$pc = Get-CimInstance Win32_ComputerSystem
@{ Maker = $pc.Manufacturer; Model = $pc.Model; System = $os.Caption
   UpSeconds = ($os.LocalDateTime - $os.LastBootUpTime).TotalSeconds
   TotalMemory = $os.TotalVisibleMemorySize * 1024; FreeMemory = $os.FreePhysicalMemory * 1024 } | ConvertTo-Json`, &s)
	if err != nil {
		return nil, err
	}
	model := s.Model
	if !strings.HasPrefix(model, s.Maker) {
		model = s.Maker + " " + model
	}
	tight := good
	switch free := float64(s.FreeMemory) / float64(s.TotalMemory); {
	case free < 0.05:
		tight = bad
	case free < 0.15:
		tight = warn
	}
	return []finding{
		{Name: "Computer", Value: model + ", " + strings.TrimPrefix(s.System, "Microsoft "), Status: info},
		judgeUptime(time.Duration(s.UpSeconds) * time.Second),
		judgeMemory(s.TotalMemory, 0, tight),
	}, nil
}

func checkDisk(ctx context.Context) ([]finding, error) {
	var d struct{ Free, Total int64 }
	err := powershell(ctx, `
$d = Get-CimInstance Win32_LogicalDisk | Where-Object DeviceID -eq $env:SystemDrive
@{ Free = $d.FreeSpace; Total = $d.Size } | ConvertTo-Json`, &d)
	if err != nil {
		return nil, err
	}
	return []finding{judgeDisk(d.Free, d.Total)}, nil
}

func checkBattery(ctx context.Context) ([]finding, error) {
	var b struct {
		Present        bool
		Designed, Full int64
		Cycles         int
	}
	err := powershell(ctx, `
if (-not (Get-CimInstance Win32_Battery)) { '{}'; exit }
$full = Get-CimInstance -Namespace root/wmi BatteryFullChargedCapacity | Select-Object -First 1
$made = Get-CimInstance -Namespace root/wmi BatteryStaticData | Select-Object -First 1
$used = Get-CimInstance -Namespace root/wmi BatteryCycleCount -ErrorAction SilentlyContinue | Select-Object -First 1
@{ Present = $true; Designed = $made.DesignedCapacity; Full = $full.FullChargedCapacity; Cycles = [int]$used.CycleCount } | ConvertTo-Json`, &b)
	if err != nil {
		return nil, err
	}
	if !b.Present {
		return nil, nil // a desktop
	}
	if b.Designed <= 0 || b.Full <= 0 {
		return []finding{{Name: "Battery", Value: "Doesn't report its health", Status: info}}, nil
	}
	return []finding{judgeBattery(int(min(100, b.Full*100/b.Designed)), b.Cycles)}, nil
}

// runningApps is every program that's running, with its share of the whole processor.
func runningApps(ctx context.Context) ([]process, error) {
	var list []struct {
		Name   string
		CPU    float64
		Memory int64
	}
	// The other checks are busy at the same time, and they aren't what slows it down.
	err := powershell(ctx, fmt.Sprintf(`
$p = Get-CimInstance Win32_PerfFormattedData_PerfProc_Process |
  Where-Object { $_.Name -notin '_Total', 'Idle' -and %[1]d -notin $_.IDProcess, $_.CreatingProcessID } |
  ForEach-Object { @{ Name = $_.Name; CPU = $_.PercentProcessorTime; Memory = $_.WorkingSetPrivate } }
ConvertTo-Json @($p)`, os.Getpid()), &list)
	if err != nil {
		return nil, err
	}
	// Windows numbers copies of a program: chrome, chrome#1, chrome#2.
	copyNumber := regexp.MustCompile(`#\d+$`)
	var running []process
	for _, p := range list {
		running = append(running, process{copyNumber.ReplaceAllString(p.Name, ""), p.CPU / float64(runtime.NumCPU()), p.Memory})
	}
	return running, nil
}

// updatesPage is where the system installs its own updates.
const updatesPage = "ms-settings:windowsupdate"

func checkUpdates(ctx context.Context) ([]finding, error) {
	var count int
	// BrowseOnly updates are the optional ones.
	err := powershell(ctx, `
(New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher().Search('IsInstalled=0 and IsHidden=0 and BrowseOnly=0').Updates.Count`, &count)
	if err != nil {
		return nil, err
	}
	return []finding{judgeUpdates(count)}, nil
}
