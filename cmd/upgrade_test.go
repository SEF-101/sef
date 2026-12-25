package cmd

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseWingetTable(t *testing.T) {
	const german = "\r   - \r   \\ \r" + `Name                           ID                     Version      Verfügbar
-----------------------------------------------------------------------------
PuTTY release 0.81 (64-bit)    PuTTY.PuTTY            0.81.0.0     0.83.0.0
Some App                       Some.Very.Long.Packag… < 1.2        1.3
2 Aktualisierungen verfügbar.

Die folgenden Pakete brauchen --include-unknown oder so
Name    ID          Version  Verfügbar
--------------------------------------
Discord Discord.Dis 1.0      1.1
`
	got := parseWingetTable(german)
	if len(got) != 2 || got[0].name != "PuTTY" && got[0].name != "PuTTY release 0.81 (64-bit)" || got[0].to != "0.83.0.0" {
		t.Fatalf("got %+v", got)
	}
	if got[1].name != "Some App" || got[1].from != "<1.2" || got[1].to != "1.3" {
		t.Errorf("got %+v", got[1])
	}
	if id := wingetID(got[1].ids[0]); len(id) != 1 || id[0] != "Some.Very.Long.Packag" {
		t.Errorf("id = %v", id)
	}
	if id := wingetID("PuTTY.PuTTY"); len(id) != 2 || id[1] != "--exact" {
		t.Errorf("id = %v", id)
	}

	const withSource = `Name  Id       Version Available Source
----------------------------------------
jq    jqlang.jq 1.7.1  1.8.2     winget
1 upgrades available.`
	if got := parseWingetTable(withSource); len(got) != 1 || got[0].ids[0] != "jqlang.jq" || got[0].to != "1.8.2" {
		t.Errorf("got %+v", got)
	}
	if got := parseWingetTable("No installed package found matching input criteria."); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestPickingUpgrades(t *testing.T) {
	waiting := []upgrade{{name: "Zoom", ids: []string{"Zoom.Zoom"}}, {name: "jq", ids: []string{"jqlang.jq"}}, {name: "C", ids: []string{"c"}}}
	names := func(picked []upgrade) string {
		var all []string
		for _, u := range picked {
			all = append(all, u.name)
		}
		return strings.Join(all, " ")
	}
	for answer, want := range map[string]string{"all\n": "Zoom jq C", "\n": "", "": "", "9\n1 3\n": "Zoom C", "nope": ""} {
		var out strings.Builder
		if got := names(pickUpgrades(bufio.NewReader(strings.NewReader(answer)), &out, waiting)); got != want {
			t.Errorf("%q picked %q, want %q", answer, got, want)
		}
	}
	if got, err := namedUpgrades(waiting, []string{"JQ", "zoom", "Zoom.Zoom"}); err != nil || names(got) != "jq Zoom" {
		t.Errorf("got %s, %v", names(got), err)
	}
	if _, err := namedUpgrades(waiting, []string{"vlc"}); err == nil {
		t.Error("asking for an app with no update should say so")
	}

	var out strings.Builder
	err := runUpgrades(t.Context(), &out, waiting, func(_ context.Context, u upgrade) error {
		if u.name == "jq" {
			return errors.New("no room")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "jq") {
		t.Errorf("got %v", err)
	}
	mustContain(t, out.String(), "no room", "Updated 2 of 3")
}
