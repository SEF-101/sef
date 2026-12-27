package cmd

import (
	"context"
	"net"
)

func answers(ctx context.Context, address string) bool {
	_, err := output(ctx, "ping", "-c", "1", "-W", "2", address)
	return err == nil
}

func neighbor(ctx context.Context, address string) (string, error) {
	return output(ctx, "ip", "neigh", "show", address)
}

func canBeWoken(_ context.Context, card net.Interface) finding {
	setting := readText("/sys/class/net/" + card.Name + "/device/power/wakeup")
	if setting == "" {
		return finding{Name: "Can be woken", Value: "This network card can't do it", Status: info}
	}
	return judgeWake(setting == "enabled", "Turn it on with: sudo ethtool -s "+card.Name+" wol g. It may also need Wake on LAN turned on in the BIOS.")
}
