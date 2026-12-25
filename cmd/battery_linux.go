package cmd

import (
	"context"
	"math"
	"path/filepath"
	"strconv"
	"time"
)

var batteryChecks = []check{
	{"Charge", checkCharge},
	{"Running apps", checkBusiest},
}

func checkCharge(context.Context) ([]finding, error) {
	dir := battery()
	percent, err := strconv.Atoi(readText(filepath.Join(dir, "capacity")))
	if err != nil {
		return nil, err
	}
	state := readText(filepath.Join(dir, "status"))
	left := batteryNumber(dir, "now")
	if state == "Charging" {
		left = batteryNumber(dir, "full") - left
	}
	// How fast it fills or empties, in the same measure as what's left.
	speed, _ := strconv.ParseFloat(readText(filepath.Join(dir, "power_now")), 64)
	if speed == 0 {
		speed, _ = strconv.ParseFloat(readText(filepath.Join(dir, "current_now")), 64)
	}
	var about time.Duration
	if speed = math.Abs(speed); speed > 0 && left > 0 && left/speed < 48 {
		about = time.Duration(left / speed * float64(time.Hour))
	}
	return []finding{judgeCharge(percent, state != "Discharging", state == "Charging", about)}, nil
}

// checkBusiest stands in for energy use, which Linux doesn't keep track of.
func checkBusiest(ctx context.Context) ([]finding, error) {
	found, err := checkProcesses(ctx)
	return found[:min(1, len(found))], err
}
