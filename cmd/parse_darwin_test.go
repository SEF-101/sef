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

func TestParseSwitches(t *testing.T) {
	got := parseSwitches(`
	disabled services = {
		"com.docker.helper" => enabled
		"com.elgato.StreamDeck" => disabled
		"old.on" => false
		"old.off" => true
	}`)
	for label, want := range map[string]bool{"com.docker.helper": true, "com.elgato.StreamDeck": false, "old.on": true, "old.off": false} {
		if on, ok := got[label]; !ok || on != want {
			t.Errorf("%s is %v, want %v", label, on, want)
		}
	}
}

func TestAgentName(t *testing.T) {
	for want, agent := range map[string]launchAgent{
		"Microsoft AutoUpdate": {ProgramArguments: []string{"/Library/MAU2.0/Microsoft AutoUpdate.app/Contents/MacOS/Assistant.app/Contents/MacOS/Assistant", "--x"}},
		"watchman":             {Program: "/opt/homebrew/bin/watchman"},
		"com.sef.nothing":      {Label: "com.sef.nothing"},
	} {
		if got := agentName(agent); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
