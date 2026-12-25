package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

func currentNetwork(ctx context.Context) (network, error) {
	var n network
	text, err := output(ctx, "ip", "-json", "-4", "route", "show", "default")
	if err != nil {
		return n, err
	}
	var routes []struct{ Gateway, Dev string }
	if err := json.Unmarshal([]byte(text), &routes); err != nil {
		return n, err
	}
	if len(routes) > 0 { // the one in use is first
		n.device, n.router = routes[0].Dev, routes[0].Gateway
	}
	if n.router != "" {
		n.pinged = 5
		// ping fails when nothing answers, which leaves pings empty.
		text, _ := english(ctx, "ping", "-c", strconv.Itoa(n.pinged), "-i", "0.2", "-w", "4", n.router)
		n.pings = parsePings(text)
	}
	n.signal = parseWireless(readText("/proc/net/wireless"), n.device)
	if text, err := english(ctx, "iw", "dev", n.device, "link"); err == nil && n.signal != 0 {
		n.link = parseBand(text)
	}
	return n, nil
}

// parseWireless finds the signal for device in a line such as "wlan0: 0000 58. -52. -256 ...",
// or 0 when that device isn't on Wi-Fi.
func parseWireless(text, device string) (signal int) {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 3 && fields[0] == device+":" {
			fmt.Sscanf(fields[3], "%d", &signal)
		}
	}
	return signal
}

func parseBand(text string) string {
	match := regexp.MustCompile(`freq: (\d+)`).FindStringSubmatch(text)
	if match == nil {
		return ""
	}
	switch mhz, _ := strconv.Atoi(match[1]); {
	case mhz < 3000:
		return "2.4 GHz"
	case mhz < 5925:
		return "5 GHz"
	default:
		return "6 GHz"
	}
}
