package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
)

var specsChecks = []check{
	{"Computer", specComputer},
	{"Battery", specBattery},
}

type windowsSpecs struct {
	Maker, Model, SKU, Serial, Processor, System, Version string
	Memory                                                int64
	Slots                                                 int
	Sticks                                                []struct {
		Size  int64
		Type  int
		Speed int
	}
	Drives []struct {
		Name, Kind, Health string
		Size               int64
	}
	Graphics, Screens []string
}

func specComputer(ctx context.Context) ([]finding, error) {
	var s windowsSpecs
	err := powershell(ctx, `
$pc = Get-CimInstance Win32_ComputerSystem
$os = Get-CimInstance Win32_OperatingSystem
$cards = @(Get-CimInstance Win32_VideoController)
$sticks = @(Get-CimInstance Win32_PhysicalMemory)
$drives = @(Get-PhysicalDisk -ErrorAction SilentlyContinue | Where-Object { [string]$_.BusType -ne 'USB' })
@{ Maker = [string]$pc.Manufacturer; Model = [string]$pc.Model; SKU = [string]$pc.SystemSKUNumber
   Serial = [string](Get-CimInstance Win32_BIOS).SerialNumber
   Processor = [string](Get-CimInstance Win32_Processor | Select-Object -First 1).Name
   System = [string]$os.Caption; Version = [string](Get-ItemProperty 'HKLM:/SOFTWARE/Microsoft/Windows NT/CurrentVersion').DisplayVersion
   Memory = [long](($sticks | Measure-Object Capacity -Sum).Sum)
   Slots = [int](Get-CimInstance Win32_PhysicalMemoryArray | Measure-Object MemoryDevices -Sum).Sum
   Sticks = @($sticks | ForEach-Object { @{ Size = [long]$_.Capacity; Type = [int]$_.SMBIOSMemoryType; Speed = [int]$_.Speed } })
   Drives = @($drives | ForEach-Object { @{ Name = [string]$_.FriendlyName; Kind = [string]$_.MediaType; Health = [string]$_.HealthStatus; Size = [long]$_.Size } })
   Graphics = @($cards | ForEach-Object { [string]$_.Name })
   Screens = @($cards | Where-Object CurrentHorizontalResolution | ForEach-Object { [string]$_.CurrentHorizontalResolution + ' x ' + $_.CurrentVerticalResolution })
} | ConvertTo-Json -Depth 4`, &s)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	return s.rows(host), nil
}

func (s windowsSpecs) rows(host string) []finding {
	model := s.Model
	if !strings.HasPrefix(strings.ToLower(model), strings.ToLower(s.Maker)) {
		model = s.Maker + " " + model
	}
	var drives []string
	for _, d := range s.Drives {
		text := ui.Size(d.Size)
		if d.Kind == "SSD" {
			text += " SSD"
		} else if d.Kind == "HDD" {
			text += " hard drive"
		}
		text += " (" + strings.TrimSpace(d.Name) + ")"
		if d.Health == "Healthy" {
			text += ", healthy"
		} else if d.Health != "" {
			text += ", reports a problem: " + d.Health
		}
		drives = append(drives, text)
	}
	return specRows("Computer", model, "Name", host, "Model number", realValue(s.SKU), "Serial number", realValue(s.Serial),
		"Processor", strings.Join(strings.Fields(s.Processor), " "), "Memory", s.memory(), "Storage", strings.Join(drives, "; "),
		"Graphics", strings.Join(s.Graphics, "; "), "Screens", strings.Join(s.Screens, "; "),
		"System", strings.TrimSpace(strings.TrimPrefix(s.System, "Microsoft ")+" "+s.Version), "Warranty", warrantyPage(s.Maker))
}

// memory says how much there is and whether more would fit.
func (s windowsSpecs) memory() string {
	if s.Memory == 0 {
		return ""
	}
	// Memory is sold in powers of two, so 16 GB should not read as 17.2 GB.
	text := fmt.Sprintf("%d GB", s.Memory>>30)
	if len(s.Sticks) == 0 {
		return text
	}
	stick := s.Sticks[0]
	// The numbers the standard gives each kind. Laptops with soldered memory have LPDDR.
	if kind := map[int]string{24: "DDR3", 26: "DDR4", 29: "LPDDR3", 30: "LPDDR4", 34: "DDR5", 35: "LPDDR5"}[stick.Type]; kind != "" {
		text += " " + kind
	}
	if stick.Speed > 0 {
		text += fmt.Sprintf(" at %d MT/s", stick.Speed)
	}
	if s.Slots >= len(s.Sticks) {
		text += fmt.Sprintf(", %d of %s used", len(s.Sticks), count(s.Slots, "slot"))
	}
	return text
}

// realValue drops what makers leave in when they don't fill a number in.
func realValue(text string) string {
	text = strings.TrimSpace(text)
	for _, filler := range []string{"o.e.m", "default string", "system serial", "none", "not specified", "invalid", "sku"} {
		if strings.Contains(strings.ToLower(text), filler) {
			return ""
		}
	}
	if strings.Trim(text, "0") == "" {
		return ""
	}
	return text
}

func warrantyPage(maker string) string {
	for name, page := range map[string]string{
		"dell": "https://www.dell.com/support/home", "alienware": "https://www.dell.com/support/home",
		"lenovo": "https://pcsupport.lenovo.com/warranty-lookup",
		"hp":     "https://support.hp.com/check-warranty", "hewlett": "https://support.hp.com/check-warranty",
		"asus": "https://www.asus.com/support/warranty-status-inquiry",
	} {
		if strings.HasPrefix(strings.ToLower(maker), name) {
			return page
		}
	}
	return ""
}
