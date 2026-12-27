package cmd

import (
	"context"
	"net"
	"regexp"
)

func answers(ctx context.Context, address string) bool {
	_, err := output(ctx, "ping", "-c", "1", "-t", "2", address)
	return err == nil
}

func neighbor(ctx context.Context, address string) (string, error) {
	return output(ctx, "arp", "-n", address)
}

func canBeWoken(ctx context.Context, _ net.Interface) finding {
	text, err := output(ctx, "pmset", "-g")
	if err != nil {
		return finding{Name: "Can be woken", Value: "Couldn't check this", Status: unknown}
	}
	return judgeWake(regexp.MustCompile(`(?m)^\s*womp\s+1`).MatchString(text),
		"Turn on Wake for network access in System Settings, under Energy, or under Battery > Options on a laptop.")
}
