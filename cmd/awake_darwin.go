package cmd

import (
	"os"
	"strconv"
)

func keepAwake(screen bool) (release func(), err error) {
	what := "-ims"
	if screen {
		what = "-imsd"
	}
	return startHelper("caffeinate", what, "-w", strconv.Itoa(os.Getpid()))
}
