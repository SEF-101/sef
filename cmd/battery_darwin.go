package cmd

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var batteryChecks = []check{
	{"Charge", checkCharge},
	{"Using the most", checkEnergy},
	{"Keeping it awake", checkAwake},
}

func checkCharge(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "pmset", "-g", "batt")
	if err != nil {
		return nil, err
	}
	return parseCharge(text)
}

// parseCharge reads a line such as "-InternalBattery-0 (id=1)	89%; charging; 0:39 remaining".
func parseCharge(text string) ([]finding, error) {
	match := regexp.MustCompile(`(\d+)%; ([^;]+);(?: (\d+):(\d+) remaining)?`).FindStringSubmatch(text)
	if match == nil {
		return nil, errors.New("no charge listed")
	}
	percent, _ := strconv.Atoi(match[1])
	hours, _ := strconv.Atoi(match[3])
	minutes, _ := strconv.Atoi(match[4])
	left := time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	return []finding{judgeCharge(percent, strings.Contains(text, "'AC Power'"), match[2] == "charging" || match[2] == "finishing charge", left)}, nil
}

func checkEnergy(ctx context.Context) ([]finding, error) {
	// The first of two samples only has zeros. Names are cut short here, so ps has them.
	text, err := output(ctx, "top", "-l", "2", "-s", "3", "-stats", "pid,power")
	if err != nil {
		return nil, err
	}
	names, err := output(ctx, "ps", "-Aco", "pid=,comm=")
	if err != nil {
		return nil, err
	}
	return []finding{judgeEnergy(parseEnergy(text, names))}, nil
}

func parseEnergy(top, ps string) []process {
	names := map[string]string{}
	for _, line := range strings.Split(ps, "\n") {
		if pid, name, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			names[pid] = appName(strings.TrimSpace(name))
		}
	}
	var running []process
	for _, line := range strings.Split(top[max(0, strings.LastIndex(top, "PID")):], "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || names[fields[0]] == "" {
			continue // including top itself, which is gone by now
		}
		if power, err := strconv.ParseFloat(fields[1], 64); err == nil {
			running = append(running, process{name: names[fields[0]], cpu: power})
		}
	}
	return running
}

func checkAwake(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "pmset", "-g", "assertions")
	if err != nil {
		return nil, err
	}
	f := finding{Name: "Kept awake by", Value: "Nothing", Status: info}
	if awake := parseAwake(text); len(awake) > 0 {
		f.Value = strings.Join(awake, ", ")
		f.Advice = "It won't go to sleep by itself until these stop."
	}
	return []finding{f}, nil
}

// parseAwake lists who has kept the Mac from sleeping for a while. Short ones come and go
// all the time.
func parseAwake(text string) []string {
	line := regexp.MustCompile(`(?m)^\s*pid \d+\((.+?)\): \[\w+\] (\d+):(\d+):\d+ (\w+)`)
	var awake []string
	for _, match := range line.FindAllStringSubmatch(text, -1) {
		hours, _ := strconv.Atoi(match[2])
		minutes, _ := strconv.Atoi(match[3])
		name := appName(match[1])
		if name == "coreaudiod" {
			name = "Playing or recording sound"
		}
		if hours*60+minutes < 10 || name == "powerd" || !strings.HasPrefix(match[4], "Prevent") || slices.Contains(awake, name) {
			continue
		}
		awake = append(awake, name)
	}
	return awake
}
