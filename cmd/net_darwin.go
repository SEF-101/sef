package cmd

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
)

func currentNetwork(ctx context.Context) (network, error) {
	var n network
	route, err := output(ctx, "route", "-n", "get", "default")
	if err != nil {
		return n, err
	}
	if match := regexp.MustCompile(`interface: (\S+)`).FindStringSubmatch(route); match != nil {
		n.device = match[1]
	}
	if match := regexp.MustCompile(`gateway: (\d+\.\d+\.\d+\.\d+)`).FindStringSubmatch(route); match != nil {
		n.router = match[1]
	}
	if n.router != "" {
		n.pinged = 5
		// ping fails when nothing answers, which leaves pings empty.
		text, _ := output(ctx, "ping", "-c", strconv.Itoa(n.pinged), "-i", "0.2", "-t", "4", n.router)
		n.pings = parsePings(text)
	}
	if text, err := output(ctx, "osascript", "-l", "JavaScript", "-e", wifiScript, n.device); err == nil {
		n.signal, n.link = parseWiFi(text)
	}
	return n, nil
}

// wifiScript prints the signal and band of the device it's given, or nothing when that
// isn't on Wi-Fi. system_profiler knows them too, but takes 8 seconds because it looks for
// other networks first.
const wifiScript = `
ObjC.import('CoreWLAN')
function run(argv) {
  const wifi = $.CWWiFiClient.sharedWiFiClient.interfaceWithName(argv[0])
  if (wifi.isNil() || wifi.wlanChannel.isNil()) return ''
  return wifi.rssiValue + ' ' + wifi.wlanChannel.channelBand
}`

func parseWiFi(text string) (signal int, link string) {
	var band int
	if _, err := fmt.Sscan(text, &signal, &band); err != nil {
		return 0, ""
	}
	return signal, map[int]string{1: "2.4 GHz", 2: "5 GHz", 3: "6 GHz"}[band]
}
