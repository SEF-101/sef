package cmd

import (
	"strings"
	"testing"

	"rsc.io/qr"
)

func TestQRText(t *testing.T) {
	if got := wifiCode(`Pat's; House`, `a:b,c\d"e`); got != `WIFI:T:WPA;S:Pat's\; House;P:a\:b\,c\\d\"e;;` {
		t.Error(got)
	}
	if got := wifiCode("Cafe", ""); got != "WIFI:T:nopass;S:Cafe;;" {
		t.Error(got)
	}
	for text, want := range map[string]bool{"example.com": true, "sub.example.co.uk/page?x=1": true, "example.com:8080": true,
		"https://example.com": false, "hello there": false, "3.14": false, "pat@example.com": false, "call example.com now": false} {
		if isBareLink(text) != want {
			t.Errorf("%s: got %v", text, !want)
		}
	}
}

func TestDrawQR(t *testing.T) {
	code, err := qr.Encode("https://example.com", qr.M)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(drawQR(code, false), "\n"), "\n")
	if len(lines) != (code.Size+9)/2 {
		t.Errorf("%d lines for a size of %d", len(lines), code.Size)
	}
	// Read it back the way a camera would.
	for y := range code.Size {
		for x := range code.Size {
			r := []rune(lines[(y+4)/2])[x+4]
			black := r == '█' || r == '▀' && (y+4)%2 == 0 || r == '▄' && (y+4)%2 == 1
			if black != code.Black(x, y) {
				t.Fatalf("wrong at %d, %d", x, y)
			}
		}
	}
}
