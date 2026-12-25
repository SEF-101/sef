package cmd

import (
	"context"
	"time"
)

var batteryChecks = []check{
	{"Charge", checkCharge},
	{"Running apps", checkBusiest},
}

func checkCharge(ctx context.Context) ([]finding, error) {
	var b struct {
		Percent, Minutes  int
		Plugged, Charging bool
	}
	err := powershell(ctx, `
$b = Get-CimInstance Win32_Battery | Select-Object -First 1
$s = Get-CimInstance -Namespace root/wmi BatteryStatus | Select-Object -First 1
@{ Percent = [int]$b.EstimatedChargeRemaining; Minutes = [int]$b.EstimatedRunTime
   Plugged = [bool]$s.PowerOnline; Charging = [bool]$s.Charging } | ConvertTo-Json`, &b)
	if err != nil {
		return nil, err
	}
	// Windows gives a huge number while it doesn't know, and never says when it's full.
	if b.Minutes > 48*60 || b.Plugged {
		b.Minutes = 0
	}
	return []finding{judgeCharge(b.Percent, b.Plugged, b.Charging, time.Duration(b.Minutes)*time.Minute)}, nil
}

// checkBusiest stands in for energy use, which Windows only shows in Settings.
func checkBusiest(ctx context.Context) ([]finding, error) {
	found, err := checkProcesses(ctx)
	return found[:min(1, len(found))], err
}
