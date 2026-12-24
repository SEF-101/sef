package cmd

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func currentNetwork(ctx context.Context) (network, error) {
	var found struct {
		Device, Router, WiFi string
		Pings                []float64
	}
	const pinged = 5
	err := powershell(ctx, `
$r = Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Sort-Object { $_.RouteMetric + $_.InterfaceMetric } | Select-Object -First 1
$pings = @()
if ($r.NextHop -and $r.NextHop -ne '0.0.0.0') {
  # Wait one second each: Test-Connection takes over 20 when a router ignores pings.
  $ping = New-Object Net.NetworkInformation.Ping
  $pings = @(1..`+strconv.Itoa(pinged)+` | ForEach-Object { $ping.Send($r.NextHop, 1000) } |
    Where-Object { $_.Status -eq 'Success' } | ForEach-Object { [double]$_.RoundtripTime })
}
$ErrorActionPreference = 'SilentlyContinue'
$wifi = (netsh wlan show interfaces | Out-String)
@{ Device = $r.InterfaceAlias; Router = $r.NextHop; Pings = $pings; WiFi = $wifi } | ConvertTo-Json`, &found)
	if err != nil {
		return network{}, err
	}
	n := network{device: found.Device, router: found.Router}
	if n.router == "0.0.0.0" {
		n.router = ""
	}
	if n.router != "" {
		n.pinged = pinged
	}
	for _, ms := range found.Pings {
		n.pings = append(n.pings, time.Duration(ms*float64(time.Millisecond)))
	}
	// netsh's labels are translated, but the signal is always the only percentage.
	if n.device != "" && strings.Contains(found.WiFi, ": "+n.device) {
		if match := regexp.MustCompile(`(\d+)%`).FindStringSubmatch(found.WiFi); match != nil {
			percent, _ := strconv.Atoi(match[1])
			n.signal = percent/2 - 100 // Windows' own scale: 100% is -50 dBm
		}
	}
	return n, nil
}
