package main

import (
	"os"

	"github.com/SEF-101/sef/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
