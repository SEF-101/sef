package cmd

import "testing"

func TestParseMacSpecs(t *testing.T) {
	const text = `{"SPHardwareDataType":[{"machine_name":"iMac","machine_model":"iMac19,1","cpu_type":"6-Core Intel Core i5","current_processor_speed":"3 GHz","physical_memory":"16 GB","serial_number":"C02TEST"}],
"SPMemoryDataType":[{"dimm_type":"DDR4"}],
"SPSerialATADataType":[{"_items":[{"size_in_bytes":1000000000000,"smart_status":"Failing","spsata_medium_type":"Rotational"},{"_name":"DVD"}]}],
"SPDisplaysDataType":[{"sppci_model":"Radeon Pro","spdisplays_ndrvs":[{"_name":"iMac","_spdisplays_pixels":"5120 x 2880","spdisplays_connection_type":"spdisplays_internal"}]}]}`
	rows, err := parseMacSpecs(text, "", "15.7", "")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, plainSpecs(rows), "Computer: iMac, iMac19,1\n", "Processor: 6-Core Intel Core i5 3 GHz\n", "Memory: 16 GB DDR4\n",
		"Storage: 1.0 TB hard drive, reports a problem: Failing\n", "Screens: Built in 5120 x 2880\n", "Serial number: C02TEST\n")
	rows, _ = parseMacSpecs(text, `"product-description" = <"iMac (Retina 5K, 27-inch, 2019)">`, "15.7", "")
	mustContain(t, plainSpecs(rows), "Computer: iMac (Retina 5K, 27-inch, 2019), iMac19,1\n")
}

func TestParseOutdated(t *testing.T) {
	const text = `{"formulae":[{"name":"gh","installed_versions":["1"],"current_version":"2"},{"name":"folly","installed_versions":["1"],"current_version":"2"},
{"name":"fizz","installed_versions":["1"],"current_version":"2"},{"name":"node","installed_versions":["1"],"current_version":"2","pinned":true}],
"casks":[{"name":"zoom","installed_versions":["6.1,100"],"current_version":"6.2,200"}]}`
	got, err := parseOutdated(text, []string{"gh", "node"})
	if err != nil || len(got) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].name != "Zoom" || got[0].to != "6.2" || got[0].kind != "--cask" || got[1].name != "GitHub CLI" || len(got[2].ids) != 2 {
		t.Errorf("got %+v", got)
	}
}
