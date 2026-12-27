package cmd

import (
	"context"
	"net"
	"strconv"
	"strings"
)

func answers(ctx context.Context, address string) bool {
	// ping also says all is well when the router answers that nobody is there.
	text, err := output(ctx, "ping", "-n", "1", "-w", "2000", address)
	return err == nil && strings.Contains(text, "TTL=")
}

func neighbor(ctx context.Context, address string) (string, error) {
	return output(ctx, "arp", "-a", address)
}

func canBeWoken(ctx context.Context, card net.Interface) finding {
	var setting string
	err := powershell(ctx, `$a = Get-NetAdapter -InterfaceIndex `+strconv.Itoa(card.Index)+`
'' + ((Get-NetAdapterPowerManagement -Name $a.Name).WakeOnMagicPacket) | ConvertTo-Json`, &setting)
	switch {
	case err != nil:
		return finding{Name: "Can be woken", Value: "Couldn't check this", Status: unknown}
	case setting == "Enabled" || setting == "Disabled":
		return judgeWake(setting == "Enabled", "In Device Manager (sef open devices), open the network adapter's properties, and allow it to wake the computer under Power Management.")
	}
	return finding{Name: "Can be woken", Value: "This network card can't do it", Status: info}
}
