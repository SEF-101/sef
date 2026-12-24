package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestWordmark(t *testing.T) {
	if !strings.HasPrefix(wordmarkPath(), "M") || !strings.HasSuffix(wordmarkPath(), "Z") {
		t.Errorf("wordmark outline is broken: %.20q", wordmarkPath())
	}
	if !strings.Contains(wordmarkSVG, brandBlue) {
		t.Error("the logo must be " + brandBlue)
	}
	installer, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	normal := func(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }
	if !strings.Contains(normal(string(installer)), normal(wordmarkText)) {
		t.Error("install.sh draws a different wordmark than sef brand")
	}
}
