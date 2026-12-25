package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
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

func checkComputer(context.Context) ([]finding, error) {
	value := osRelease()["PRETTY_NAME"]
	if name := fullName(computerName()); name != "" {
		value = name + ", " + value
	}
	return []finding{{Name: "Computer", Value: value, Status: info}}, nil
}

func checkUptime(context.Context) ([]finding, error) {
	var seconds float64
	if _, err := fmt.Sscan(readText("/proc/uptime"), &seconds); err != nil {
		return nil, err
	}
	return []finding{judgeUptime(time.Duration(seconds) * time.Second)}, nil
}

func checkDisk(context.Context) ([]finding, error) {
	var system, personal syscall.Stat_t
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	places := map[string]string{"Disk": "/"}
	// Some people keep their own files on a separate disk.
	if syscall.Stat("/", &system) == nil && syscall.Stat(home, &personal) == nil && system.Dev != personal.Dev {
		places["Home disk"] = home
	}
	var found []finding
	for _, name := range []string{"Disk", "Home disk"} {
		if places[name] == "" {
			continue
		}
		var fs syscall.Statfs_t
		if err := syscall.Statfs(places[name], &fs); err != nil {
			return nil, err
		}
		size := int64(fs.Frsize)
		f := judgeDisk(int64(fs.Bavail)*size, int64(fs.Blocks)*size)
		f.Name = name
		found = append(found, f)
	}
	return found, nil
}

func checkMemory(context.Context) ([]finding, error) {
	f, err := parseMemory(readText("/proc/meminfo"))
	return []finding{f}, err
}

func parseMemory(text string) (finding, error) {
	size := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		if key, value, ok := strings.Cut(line, ":"); ok {
			kib, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(value), " kB"), 10, 64)
			size[key] = kib * 1024
		}
	}
	total := size["MemTotal"]
	if total == 0 {
		return finding{}, errors.New("no memory details")
	}
	tight := good
	switch free := float64(size["MemAvailable"]) / float64(total); {
	case free < 0.05:
		tight = bad
	case free < 0.15:
		tight = warn
	}
	return judgeMemory(wholeMemory(total), size["SwapTotal"]-size["SwapFree"], tight), nil
}

// wholeMemory adds back the bit that the hardware keeps for itself, which makes 16 GB
// look like 15.
func wholeMemory(usable int64) int64 {
	return int64(math.Ceil(float64(usable)/(1<<30))) << 30
}

// battery reads the first battery that runs the computer, not one in a mouse.
func battery() string {
	found, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, dir := range found {
		if readText(filepath.Join(dir, "type")) == "Battery" && readText(filepath.Join(dir, "scope")) != "Device" {
			return dir
		}
	}
	return ""
}

// batteryNumber reads a value that batteries give as energy or as charge.
func batteryNumber(dir, name string) float64 {
	for _, kind := range []string{"energy_", "charge_"} {
		if n, err := strconv.ParseFloat(readText(filepath.Join(dir, kind+name)), 64); err == nil {
			return n
		}
	}
	return 0
}

func checkBattery(context.Context) ([]finding, error) {
	dir := battery()
	if dir == "" {
		return nil, nil // a desktop
	}
	full, made := batteryNumber(dir, "full"), batteryNumber(dir, "full_design")
	if full <= 0 || made <= 0 {
		return []finding{{Name: "Battery", Value: "Doesn't report its health", Status: info}}, nil
	}
	cycles, _ := strconv.Atoi(readText(filepath.Join(dir, "cycle_count")))
	return []finding{judgeBattery(int(min(100, full*100/made)), cycles)}, nil
}

// runningApps is every program that's running, with its share of the whole processor.
func runningApps(ctx context.Context) ([]process, error) {
	before, beforeTotal := snapshot()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
	}
	after, total := snapshot()
	if total <= beforeTotal {
		return nil, errors.New("no processor times")
	}
	var running []process
	for pid, p := range after {
		if old, ok := before[pid]; ok {
			running = append(running, process{p.name, max(0, p.cpu-old.cpu) / (total - beforeTotal) * 100, p.memory})
		}
	}
	return running, nil
}

// snapshot is every program with the processor time it has used so far, and how much
// time has passed on all processors together.
func snapshot() (map[string]process, float64) {
	first, _, _ := strings.Cut(readText("/proc/stat"), "\n")
	total := 0.0
	for i, field := range strings.Fields(first) {
		// The last two are already part of the first ones.
		if n, err := strconv.ParseFloat(field, 64); err == nil && i <= 8 {
			total += n
		}
	}
	running := map[string]process{}
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, file := range files {
		dir := filepath.Dir(file)
		name, parent, cpu, ok := parseStat(readText(file))
		if own := strconv.Itoa(os.Getpid()); !ok || parent == own || filepath.Base(dir) == own || parent == "2" {
			// It ended just now, it's sef checking things, or it's a part of Linux itself,
			// which all belong to process 2.
			continue
		}
		// Names are cut off at 15 letters, so look at how it was started.
		command, _, _ := strings.Cut(readText(filepath.Join(dir, "cmdline")), "\x00")
		if base := filepath.Base(command); len(name) == 15 && strings.HasPrefix(base, name) {
			name = base
		}
		// Memory that programs share would count again for each of them.
		var all, resident, shared int64
		fmt.Sscan(readText(filepath.Join(dir, "statm")), &all, &resident, &shared)
		running[filepath.Base(dir)] = process{name, cpu, (resident - shared) * int64(os.Getpagesize())}
	}
	return running, total
}

// parseStat reads "12 (name) S ..." where a name can have spaces and brackets.
func parseStat(text string) (name, parent string, cpu float64, ok bool) {
	open, shut := strings.Index(text, "("), strings.LastIndex(text, ")")
	if open < 0 || shut < open {
		return "", "", 0, false
	}
	fields := strings.Fields(text[shut+1:])
	if len(fields) < 13 {
		return "", "", 0, false
	}
	user, _ := strconv.ParseFloat(fields[11], 64)
	system, _ := strconv.ParseFloat(fields[12], 64)
	return text[open+1 : shut], fields[1], user + system, true
}

var errOnlyApt = errors.New("this only works on Linux systems that use apt, such as Ubuntu, Debian and Mint")

// updatesPage is where the system installs its own updates.
const updatesPage = "" // sef upgrade installs them

func checkUpdates(ctx context.Context) ([]finding, error) {
	waiting, err := aptWaiting(ctx)
	if errors.Is(err, errOnlyApt) {
		return []finding{{Name: "Updates", Value: "Can't be checked on this kind of Linux", Status: info}}, nil
	}
	if err != nil {
		return nil, err
	}
	f := judgeUpdates(len(waiting))
	if len(waiting) > 0 {
		f.Advice, f.Run = "", "sef upgrade"
	}
	found := []finding{f}
	if _, err := os.Stat("/run/reboot-required"); err == nil {
		found = append(found, finding{Name: "Restart", Value: "Needed to finish installing updates", Status: warn, Advice: "Restart when you have time."})
	}
	return found, nil
}

// aptPackage is an update that apt has ready.
type aptPackage struct{ name, from, to string }

func aptWaiting(ctx context.Context) ([]aptPackage, error) {
	// This only pretends, so it needs no password.
	text, err := english(ctx, "apt-get", "--simulate", "--with-new-pkgs", "-o", "Debug::NoLocking=true", "upgrade")
	if err != nil {
		if _, missing := os.Stat("/usr/bin/apt-get"); missing != nil {
			return nil, errOnlyApt
		}
		return nil, err
	}
	return parseApt(text), nil
}

// parseApt reads lines such as "Inst gh [2.1] (2.2 stable [amd64])". Ones without an old
// version are new parts that an update needs.
func parseApt(text string) []aptPackage {
	line := regexp.MustCompile(`^Inst (\S+) \[([^\]]+)\] \((\S+) `)
	var waiting []aptPackage
	for lines := bufio.NewScanner(strings.NewReader(text)); lines.Scan(); {
		if match := line.FindStringSubmatch(lines.Text()); match != nil {
			waiting = append(waiting, aptPackage{match[1], match[2], match[3]})
		}
	}
	return waiting
}
