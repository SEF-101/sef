package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"time"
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
	if text, err := output(ctx, "system_profiler", "SPAirPortDataType", "-json"); err == nil {
		n.signal, n.link = parseWiFi(text, n.device)
	}
	return n, nil
}

func parsePings(text string) []time.Duration {
	var times []time.Duration
	for _, match := range regexp.MustCompile(`time=([\d.]+) ms`).FindAllStringSubmatch(text, -1) {
		if ms, err := strconv.ParseFloat(match[1], 64); err == nil {
			times = append(times, time.Duration(ms*float64(time.Millisecond)))
		}
	}
	return times
}

// parseWiFi finds the signal for device, or 0 when that device isn't on Wi-Fi.
func parseWiFi(text, device string) (signal int, link string) {
	var data struct {
		WiFi []struct {
			Interfaces []struct {
				Name    string `json:"_name"`
				Current struct {
					Signal  string `json:"spairport_signal_noise"`
					Channel string `json:"spairport_network_channel"`
				} `json:"spairport_current_network_information"`
			} `json:"spairport_airport_interfaces"`
		} `json:"SPAirPortDataType"`
	}
	if json.Unmarshal([]byte(text), &data) != nil {
		return 0, ""
	}
	for _, w := range data.WiFi {
		for _, i := range w.Interfaces {
			if i.Name != device {
				continue
			}
			fmt.Sscanf(i.Current.Signal, "%d dBm", &signal)
			if match := regexp.MustCompile(`\((\d)GHz`).FindStringSubmatch(i.Current.Channel); match != nil {
				link = map[string]string{"2": "2.4 GHz", "5": "5 GHz", "6": "6 GHz"}[match[1]]
			}
		}
	}
	return signal, link
}
