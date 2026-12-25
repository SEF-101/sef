package cmd

import (
	"bufio"
	"strings"
	"testing"
)

func TestFixedNames(t *testing.T) {
	before := []finding{{Name: "Firewall", Status: warn}, {Name: "Remote apps", Status: warn}, {Name: "System", Status: bad},
		{Name: "Screen lock", Status: warn}, {Name: "Sign-in"}}
	after := []finding{{Name: "Firewall"}, {Name: "System", Status: bad}, {Name: "Screen lock", Status: unknown}, {Name: "Sign-in"}}
	if got := strings.Join(fixedNames(before, after), ", "); got != "Firewall, Remote apps" {
		t.Errorf("got %s", got)
	}
}

func TestSecureNeedsAYes(t *testing.T) {
	if len(securityChecks) == 0 {
		t.Skip("no security checks for this system")
	}
	found := []finding{{Name: "Firewall", Value: "Off", Status: warn}, {Name: "Remote access", Value: "Remote Desktop and SSH turned on", Status: warn}}
	for _, dryRun := range []bool{true, false} {
		var out strings.Builder
		fixed, after, err := fixSecurity(t.Context(), bufio.NewReader(strings.NewReader("")), &out, found, dryRun, false)
		if len(fixed) > 0 || len(after) != 2 || err != nil {
			t.Errorf("got %v, %v, %v", fixed, after, err)
		}
		mustContain(t, out.String(), "Turn on the firewall?", "was changed")
	}
	// Nothing may cut off the connection it's running over.
	if fix, ok := secureFixFor(found[1], true); ok {
		t.Errorf("offered %+v over remote access", fix)
	}
}
