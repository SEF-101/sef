package cmd

import "testing"

func TestPlainSpecs(t *testing.T) {
	rows := append(specRows("Processor", " Intel® Core™ i5 ", "Model number", " "), finding{Name: "Battery", Status: unknown, Value: "?"})
	if got := plainSpecs(rows); got != "Processor: Intel Core i5\n" {
		t.Errorf("got %q", got)
	}
}
