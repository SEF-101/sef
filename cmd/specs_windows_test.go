package cmd

import (
	"encoding/json"
	"testing"
)

func TestWindowsSpecs(t *testing.T) {
	var s windowsSpecs
	if err := json.Unmarshal([]byte(`{"Maker":"LENOVO","Model":"20XW","SKU":"Default string","Serial":"To be filled by O.E.M.","Processor":"Intel  Core i5","System":"Microsoft Windows 11 Pro","Version":"24H2",
"Memory":17179869184,"Slots":4,"Sticks":[{"Size":8589934592,"Type":26,"Speed":3200},{"Size":8589934592,"Type":26,"Speed":3200}],
"Drives":[{"Name":"Samsung 980","Kind":"SSD","Health":"Warning","Size":500000000000}]}`), &s); err != nil {
		t.Fatal(err)
	}
	text := plainSpecs(s.rows("PC"))
	mustContain(t, text, "Computer: LENOVO 20XW\n", "Memory: 16 GB DDR4 at 3200 MT/s, 2 of 4 slots used\n",
		"Storage: 500.0 GB SSD (Samsung 980), reports a problem: Warning\n", "System: Windows 11 Pro 24H2\n", "warranty-lookup")
	mustNotContain(t, text, "O.E.M", "Default string", "Model number")
}
