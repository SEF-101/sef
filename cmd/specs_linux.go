package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
)

var specsChecks = []check{
	{"Computer", specComputer},
	{"Battery", specBattery},
}

func specComputer(ctx context.Context) ([]finding, error) {
	maker, model := computerName()
	host, _ := os.Hostname()
	const dmi = "/sys/class/dmi/id/"
	rows := specRows("Computer", fullName(maker, model), "Name", host, "Model number", realValue(readText(dmi+"product_sku")))
	// Linux only shows this to administrators.
	serial, err := os.ReadFile(dmi + "product_serial")
	if errors.Is(err, fs.ErrPermission) {
		rows = append(rows, finding{Name: "Serial number", Value: "To see it: sudo cat " + dmi + "product_serial", Status: unknown})
	} else {
		rows = append(rows, specRows("Serial number", realValue(string(serial)))...)
	}

	var usable int64
	fmt.Sscanf(readText("/proc/meminfo"), "MemTotal: %d kB", &usable)
	sticks, _ := output(ctx, "udevadm", "info", "--query=property", "--path=/sys/class/dmi/id")
	disks, _ := output(ctx, "lsblk", "--json", "--bytes", "--nodeps", "--output", "NAME,SIZE,MODEL,ROTA,TYPE,TRAN")
	cards, _ := english(ctx, "lspci", "-mm")
	return append(rows, specRows("Processor", processorName(ctx), "Memory", parseSticks(sticks, wholeMemory(usable*1024)),
		"Storage", parseDisks(disks), "Graphics", parseCards(cards), "Screens", screens("/sys/class/drm"),
		"System", osRelease()["PRETTY_NAME"], "Warranty", warrantyPage(maker))...), nil
}

func processorName(ctx context.Context) string {
	if match := regexp.MustCompile(`(?m)^model name\s*: (.+)$`).FindStringSubmatch(readText("/proc/cpuinfo")); match != nil {
		return strings.Join(strings.Fields(match[1]), " ")
	}
	text, _ := english(ctx, "lscpu") // ARM processors only have a number in the file
	if match := regexp.MustCompile(`(?m)^Model name:\s*(.+)$`).FindStringSubmatch(text); match != nil && match[1] != "-" {
		return match[1]
	}
	return ""
}

// parseSticks adds the kind of memory and the free slots, where the system knows them.
func parseSticks(text string, total int64) string {
	about := parseSettings(text)
	value := fmt.Sprintf("%d GB", total>>30)
	slots, used, kind, speed := 0, 0, "", ""
	fmt.Sscan(about["MEMORY_ARRAY_NUM_DEVICES"], &slots)
	for i := range slots {
		stick := fmt.Sprintf("MEMORY_DEVICE_%d_", i)
		if about[stick+"SIZE"] == "" || about[stick+"PRESENT"] == "0" {
			continue
		}
		used++
		kind, speed = about[stick+"TYPE"], about[stick+"CONFIGURED_SPEED_MTS"]
	}
	if used == 0 {
		return value
	}
	if strings.Contains(kind, "DDR") {
		value += " " + kind
	}
	if speed != "" {
		value += " at " + speed + " MT/s"
	}
	return value + fmt.Sprintf(", %d of %s used", used, count(slots, "slot"))
}

func parseDisks(text string) string {
	var list struct {
		Disks []struct {
			Name, Model, Type, Tran string
			Size                    int64
			Rota                    bool
		} `json:"blockdevices"`
	}
	if json.Unmarshal([]byte(text), &list) != nil {
		return ""
	}
	var disks []string
	for _, d := range list.Disks {
		// Compressed memory also shows up as a disk.
		if d.Type != "disk" || d.Size == 0 || d.Tran == "usb" || strings.HasPrefix(d.Name, "zram") {
			continue
		}
		text := ui.Size(d.Size) + " SSD"
		if d.Rota {
			text = ui.Size(d.Size) + " hard drive"
		}
		if model := strings.TrimSpace(d.Model); model != "" {
			text += " (" + model + ")"
		}
		disks = append(disks, text)
	}
	return strings.Join(disks, "; ")
}

// parseCards reads lines such as: 00:02.0 "VGA compatible controller" "Intel" "UHD 620" ...
func parseCards(text string) string {
	var cards []string
	for _, match := range regexp.MustCompile(`(?m)^\S+ "(?:VGA compatible|3D|Display) controller" "([^"]*)" "([^"]*)"`).FindAllStringSubmatch(text, -1) {
		cards = append(cards, match[1]+" "+match[2])
	}
	return strings.Join(cards, "; ")
}

// screens lists what's plugged in, from folders such as card1-eDP-1.
func screens(root string) string {
	states, _ := filepath.Glob(filepath.Join(root, "card*-*", "status"))
	var found []string
	for _, state := range states {
		dir := filepath.Dir(state)
		best, _, _ := strings.Cut(readText(filepath.Join(dir, "modes")), "\n")
		if readText(state) != "connected" || best == "" {
			continue
		}
		_, plug, _ := strings.Cut(filepath.Base(dir), "-")
		if strings.HasPrefix(plug, "eDP") || strings.HasPrefix(plug, "LVDS") {
			plug = "Built in"
		}
		found = append(found, plug+" "+strings.Replace(best, "x", " x ", 1))
	}
	return strings.Join(found, "; ")
}
