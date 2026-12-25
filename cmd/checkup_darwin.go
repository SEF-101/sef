package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var checkupChecks = []check{
	{"Computer", checkComputer},
	{"Last restart", checkUptime},
	{"Disk", checkDisk},
	{"Personal files", checkPersonal},
	{"Startup", checkStartup},
	{"Memory", checkMemory},
	{"Battery", checkBattery},
	{"Running apps", checkProcesses},
	{"Crashes", checkCrashes},
	{"Updates", checkUpdates},
}

func checkComputer(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "system_profiler", "SPHardwareDataType", "-json")
	if err != nil {
		return nil, err
	}
	var data struct {
		Hardware []struct {
			Name  string `json:"machine_name"`
			Chip  string `json:"chip_type"`
			Intel string `json:"cpu_type"`
		} `json:"SPHardwareDataType"`
	}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, err
	}
	if len(data.Hardware) == 0 {
		return nil, errors.New("no hardware listed")
	}
	system, err := output(ctx, "sw_vers", "-productVersion")
	if err != nil {
		return nil, err
	}
	hw := data.Hardware[0]
	value := hw.Name
	if chip := hw.Chip + hw.Intel; chip != "" {
		value += ", " + chip
	}
	return []finding{{Name: "Computer", Value: value + ", macOS " + system, Status: info}}, nil
}

func checkUptime(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "sysctl", "-n", "kern.boottime")
	if err != nil {
		return nil, err
	}
	match := regexp.MustCompile(`sec = (\d+)`).FindStringSubmatch(text)
	if match == nil {
		return nil, errors.New("no boot time")
	}
	seconds, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return nil, err
	}
	return []finding{judgeUptime(time.Since(time.Unix(seconds, 0)))}, nil
}

func checkDisk(context.Context) ([]finding, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs("/", &fs); err != nil {
		return nil, err
	}
	size := int64(fs.Bsize)
	return []finding{judgeDisk(int64(fs.Bavail)*size, int64(fs.Blocks)*size)}, nil
}

func checkMemory(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "sysctl", "-n", "hw.memsize", "kern.memorystatus_vm_pressure_level", "vm.swapusage")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(text, "\n")
	if len(lines) != 3 {
		return nil, fmt.Errorf("unexpected memory details: %q", text)
	}
	total, err := strconv.ParseInt(lines[0], 10, 64)
	if err != nil {
		return nil, err
	}
	// 1 is normal, 2 is a warning, 4 is critical.
	tight := map[string]status{"2": warn, "4": bad}[lines[1]]
	return []finding{judgeMemory(total, parseSwapUsed(lines[2]), tight)}, nil
}

// parseSwapUsed reads "total = 2048.00M  used = 1024.00M  free = ...".
func parseSwapUsed(text string) int64 {
	match := regexp.MustCompile(`used = ([\d.]+)M`).FindStringSubmatch(text)
	if match == nil {
		return 0
	}
	megabytes, _ := strconv.ParseFloat(match[1], 64)
	return int64(megabytes * (1 << 20))
}

func checkBattery(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "system_profiler", "SPPowerDataType", "-json")
	if err != nil {
		return nil, err
	}
	var data struct {
		Power []struct {
			Health *struct {
				Cycles  int    `json:"sppower_battery_cycle_count"`
				Maximum string `json:"sppower_battery_health_maximum_capacity"`
			} `json:"sppower_battery_health_info"`
		} `json:"SPPowerDataType"`
	}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, err
	}
	for _, p := range data.Power {
		if p.Health == nil {
			continue
		}
		health, err := strconv.Atoi(strings.TrimSuffix(p.Health.Maximum, "%"))
		if err != nil {
			return nil, err
		}
		return []finding{judgeBattery(health, p.Health.Cycles)}, nil
	}
	return nil, nil // a desktop Mac
}

// runningApps is every program that's running, with its share of the whole processor.
func runningApps(ctx context.Context) ([]process, error) {
	text, err := output(ctx, "ps", "-Aceo", "pcpu=,rss=,comm=")
	if err != nil {
		return nil, err
	}
	return parseProcesses(text, runtime.NumCPU()), nil
}

// parseProcesses reads ps output, where CPU is a share of one core and memory is in KiB.
func parseProcesses(text string, cores int) []process {
	var running []process
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		cpu, cpuErr := strconv.ParseFloat(fields[0], 64)
		memory, memoryErr := strconv.ParseInt(fields[1], 10, 64)
		if cpuErr != nil || memoryErr != nil {
			continue
		}
		running = append(running, process{appName(strings.Join(fields[2:], " ")), cpu / float64(cores), memory * 1024})
	}
	return running
}

// appName is the app that a program belongs to.
func appName(program string) string {
	// "Slack Helper (Renderer)" is part of Slack.
	name, _, _ := strings.Cut(program, " Helper")
	// Unnamed system parts look like com.apple.Virtualization.VirtualMachine.
	if strings.HasPrefix(name, "com.apple.") {
		name = name[strings.LastIndex(name, ".")+1:]
	}
	return name
}

// updatesPage is where the system installs its own updates.
const updatesPage = settingsPage + "Software-Update-Settings.extension"

func checkUpdates(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "softwareupdate", "--list")
	if err != nil {
		return nil, err
	}
	return []finding{judgeUpdates(strings.Count(text, "* Label:"))}, nil
}
