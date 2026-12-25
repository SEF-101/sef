package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/SEF-101/sef/internal/ui"
)

var specsChecks = []check{
	{"Computer", specComputer},
	{"Battery", specBattery},
}

func specComputer(ctx context.Context) ([]finding, error) {
	text, err := output(ctx, "system_profiler", "SPHardwareDataType", "SPMemoryDataType", "SPNVMeDataType",
		"SPSerialATADataType", "SPDisplaysDataType", "-json")
	if err != nil {
		return nil, err
	}
	// The full name, such as "MacBook Pro (14-inch, Nov 2024)". Older Macs don't have it.
	product, _ := output(ctx, "ioreg", "-l", "-p", "IODeviceTree", "-n", "product")
	system, err := output(ctx, "sw_vers", "-productVersion")
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	rows, err := parseMacSpecs(text, product, system, strings.TrimSuffix(host, ".local"))
	if err != nil {
		return nil, err
	}
	// Virtual Macs don't list their drive, but its size is still known.
	if !slices.ContainsFunc(rows, func(f finding) bool { return f.Name == "Storage" }) {
		var fs syscall.Statfs_t
		if err := syscall.Statfs("/", &fs); err == nil {
			rows = append(rows, specRows("Storage", ui.Size(int64(fs.Blocks)*int64(fs.Bsize)))...)
		}
	}
	return rows, nil
}

func parseMacSpecs(text, product, system, host string) ([]finding, error) {
	type drive struct {
		Size  int64  `json:"size_in_bytes"`
		Smart string `json:"smart_status"`
		// Spinning says how fast a hard drive turns, and is missing for an SSD.
		Medium string `json:"spsata_medium_type"`
	}
	type controller struct {
		Drives []drive `json:"_items"`
	}
	var data struct {
		Hardware []struct {
			Name   string `json:"machine_name"`
			Model  string `json:"machine_model"`
			Number string `json:"model_number"`
			Chip   string `json:"chip_type"`
			Intel  string `json:"cpu_type"`
			Speed  string `json:"current_processor_speed"`
			Memory string `json:"physical_memory"`
			Serial string `json:"serial_number"`
		} `json:"SPHardwareDataType"`
		Memory []struct {
			Type string `json:"dimm_type"`
		} `json:"SPMemoryDataType"`
		NVMe     []controller `json:"SPNVMeDataType"`
		SATA     []controller `json:"SPSerialATADataType"`
		Graphics []struct {
			Model   string `json:"sppci_model"`
			Cores   string `json:"sppci_cores"`
			Screens []struct {
				Name   string `json:"_name"`
				Pixels string `json:"_spdisplays_pixels"`
				Kind   string `json:"spdisplays_connection_type"`
			} `json:"spdisplays_ndrvs"`
		} `json:"SPDisplaysDataType"`
	}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, err
	}
	if len(data.Hardware) == 0 {
		return nil, errors.New("no hardware listed")
	}
	hw := data.Hardware[0]
	name := hw.Name
	if match := regexp.MustCompile(`"product-(?:description|name)" = <"([^"]+)">`).FindStringSubmatch(product); match != nil {
		name = match[1]
	}
	if hw.Model != "" {
		name += ", " + hw.Model
	}
	processor := strings.TrimSpace(hw.Chip + hw.Intel + " " + hw.Speed)
	memory := hw.Memory
	if len(data.Memory) > 0 && !strings.EqualFold(data.Memory[0].Type, "unknown") {
		memory = strings.TrimSpace(memory + " " + data.Memory[0].Type)
	}
	var drives, graphics, screens []string
	for _, c := range append(data.NVMe, data.SATA...) {
		for _, d := range c.Drives {
			if d.Size == 0 {
				continue // a disc drive with nothing in it
			}
			text := ui.Size(d.Size) + " SSD"
			if strings.Contains(strings.ToLower(d.Medium), "rotational") {
				text = ui.Size(d.Size) + " hard drive"
			}
			switch d.Smart {
			case "":
			case "Verified":
				text += ", healthy"
			default:
				text += ", reports a problem: " + d.Smart
			}
			drives = append(drives, text)
		}
	}
	for _, g := range data.Graphics {
		text := g.Model
		if g.Cores != "" {
			text += ", " + g.Cores + " cores"
		}
		graphics = append(graphics, text)
		for _, s := range g.Screens {
			if s.Kind == "spdisplays_internal" {
				s.Name = "Built in"
			}
			screens = append(screens, strings.TrimSpace(s.Name+" "+s.Pixels))
		}
	}
	return specRows("Computer", name, "Name", host, "Model number", hw.Number, "Serial number", hw.Serial,
		"Processor", processor, "Memory", memory, "Storage", strings.Join(drives, "; "),
		"Graphics", strings.Join(graphics, "; "), "Screens", strings.Join(screens, "; "),
		"System", "macOS "+system, "Warranty", "https://checkcoverage.apple.com"), nil
}
