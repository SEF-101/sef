//go:build !windows

package cmd

import (
	"regexp"
	"strconv"
	"time"
)

// parsePings reads the answer times that ping prints.
func parsePings(text string) []time.Duration {
	var times []time.Duration
	for _, match := range regexp.MustCompile(`time=([\d.]+) ms`).FindAllStringSubmatch(text, -1) {
		if ms, err := strconv.ParseFloat(match[1], 64); err == nil {
			times = append(times, time.Duration(ms*float64(time.Millisecond)))
		}
	}
	return times
}
