package cmd

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestHardwareAddresses(t *testing.T) {
	for text, want := range map[string]string{
		"? (192.168.1.1) at 3c:22:fb:1:2:3 on en0 ifscope [ethernet]":                 "3c:22:fb:01:02:03",
		"  192.168.1.20          3c-22-fb-01-02-03     dynamic":                       "3c:22:fb:01:02:03",
		"192.168.1.20 dev eth0 lladdr 3c:22:fb:01:02:03 REACHABLE":                    "3c:22:fb:01:02:03",
		"192.168.1.1 (192.168.1.1) -- no entry":                                       "",
		"? (192.168.1.9) at (incomplete) on en0 ifscope [ethernet]":                   "",
		"ether 02:00:00:00:00:00":                                                     "", // hidden by macOS
		"? (224.0.0.251) at 1:0:5e:0:0:fb on en0 ifscope permanent [ethernet]":        "",
		"Interface: 192.168.1.21 --- 0x5\n  192.168.1.20  00-00-00-00-00-00  invalid": "",
	} {
		got, err := readHardware(text)
		if got.String() != want || (err == nil) != (want != "") {
			t.Errorf("%q gave %q, %v", text, got, err)
		}
	}
}

func TestBroadcast(t *testing.T) {
	for network, want := range map[string]string{"192.168.1.21/24": "192.168.1.255", "10.4.7.2/22": "10.4.7.255", "100.64.0.1/32": "<nil>",
		"169.254.3.4/16": "<nil>", "fe80::1/64": "<nil>"} {
		ip, n, err := net.ParseCIDR(network)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		if got := broadcast(n).String(); got != want {
			t.Errorf("%s gave %s, want %s", network, got, want)
		}
	}
}

// TestWakeArrives sends one to this computer, and reads what a network card would see.
func TestWakeArrives(t *testing.T) {
	here := net.IPv4(127, 0, 0, 1)
	card, err := net.ListenUDP("udp4", &net.UDPAddr{IP: here})
	if err != nil {
		t.Fatal(err)
	}
	defer card.Close()
	hardware := net.HardwareAddr{0x3c, 0x22, 0xfb, 1, 2, 3}
	if err := sendWake(hardware, []wakeTarget{{&net.UDPAddr{IP: here}, card.LocalAddr().(*net.UDPAddr)}}); err != nil {
		t.Fatal(err)
	}
	card.SetReadDeadline(time.Now().Add(5 * time.Second))
	got := make([]byte, 200)
	n, err := card.Read(got)
	if err != nil || n != 102 || !bytes.Equal(got[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(got[96:n], hardware) {
		t.Errorf("got %d bytes, %v: %x", n, err, got[:n])
	}
	if sendWake(hardware, nil) == nil {
		t.Error("said it was sent without a network")
	}
}
