package cmd

import "testing"

func TestMacParsing(t *testing.T) {
	if got := parseSwapUsed("total = 2048.00M  used = 1024.00M  free = 1024.00M  (encrypted)"); got != 1<<30 {
		t.Errorf("swap = %d", got)
	}
	got := parseProcesses(" 80.0 1000 Slack Helper (Renderer)\n  1.0 5 com.apple.Virtualization.VirtualMachine", 8)
	if len(got) != 2 || got[0] != (process{"Slack", 10, 1024000}) || got[1].name != "VirtualMachine" {
		t.Errorf("processes = %+v", got)
	}
	if got := parsePings("64 bytes from 192.168.1.1: icmp_seq=0 ttl=64 time=3.5 ms\nRequest timeout for icmp_seq 1"); len(got) != 1 {
		t.Errorf("pings = %v", got)
	}
	wifi := `{"SPAirPortDataType":[{"spairport_airport_interfaces":[{"_name":"en0","spairport_current_network_information":{"spairport_signal_noise":"-51 dBm / -93 dBm","spairport_network_channel":"44 (5GHz, 80MHz)"}}]}]}`
	if signal, link := parseWiFi(wifi, "en0"); signal != -51 || link != "5 GHz" {
		t.Errorf("wifi = %d, %q", signal, link)
	}
	if signal, _ := parseWiFi(wifi, "en7"); signal != 0 {
		t.Error("a cable connection should have no Wi-Fi signal")
	}
}
