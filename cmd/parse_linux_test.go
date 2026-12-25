package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLinuxCheckupParsing(t *testing.T) {
	f, err := parseMemory("MemTotal:       16000000 kB\nMemAvailable:     400000 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB")
	if err != nil || f.Status != bad {
		t.Errorf("memory = %+v, %v", f, err)
	}
	if wholeMemory(16000000*1024) != 16<<30 {
		t.Error("16 GB should not look like 15")
	}
	name, parent, cpu, ok := parseStat("12 (a (b) c) S 1 2 3 4 5 6 7 8 9 10 30 12 0 0")
	if !ok || name != "a (b) c" || parent != "1" || cpu != 42 {
		t.Errorf("stat = %q, %v, %v", name, cpu, ok)
	}
	got := parseApt("Inst gh [2.1] (2.2 stable [amd64])\nInst new-part (1.0 stable [amd64])\nConf gh (2.2 stable [amd64])")
	if len(got) != 1 || got[0] != (aptPackage{"gh", "2.1", "2.2"}) {
		t.Errorf("apt = %+v", got)
	}
	if up := aptUpgrades([]aptPackage{{"gh", "2.1", "2.2"}, {"libc6", "1", "2"}, {"bash", "1", "2"}}); len(up) != 2 || up[0].name != "GitHub CLI" || up[1].from != "2 packages" {
		t.Errorf("upgrades = %+v", up)
	}
	if up := parseFlatpaks("org.gimp.GIMP\tGIMP\t3.1"); len(up) != 1 || up[0].to != "3.1" {
		t.Errorf("flatpaks = %+v", up)
	}
}

func TestLinuxCrashParsing(t *testing.T) {
	now := time.Now()
	c, ok := crashFromReport("_usr_libexec_gvfsd.1000.crash", now)
	if !ok || c.app != "gvfsd" || !c.system {
		t.Errorf("report = %+v", c)
	}
	text := `[{"time":1700000000000000,"exe":"/usr/bin/gedit"}]`
	if got := parseCoredumps(text, time.Unix(1600000000, 0)); len(got) != 1 || got[0].app != "gedit" || got[0].system {
		t.Errorf("dumps = %+v", got)
	}
	if got := parseCoredumps(text, now); len(got) != 0 {
		t.Errorf("old dumps should be left out, got %+v", got)
	}
}

func TestLinuxSpecsParsing(t *testing.T) {
	sticks := "MEMORY_ARRAY_NUM_DEVICES=2\nMEMORY_DEVICE_0_SIZE=17179869184\nMEMORY_DEVICE_0_TYPE=DDR5\nMEMORY_DEVICE_0_CONFIGURED_SPEED_MTS=5600\nMEMORY_DEVICE_1_PRESENT=0"
	if got := parseSticks(sticks, 16<<30); got != "16 GB DDR5 at 5600 MT/s, 1 of 2 slots used" {
		t.Errorf("memory = %q", got)
	}
	if got := parseSticks("", 8<<30); got != "8 GB" {
		t.Errorf("memory = %q", got)
	}
	disks := `{"blockdevices":[{"name":"nvme0n1","size":512110190592,"model":"Samsung ","rota":false,"type":"disk","tran":"nvme"},{"name":"sdb","size":99,"model":"Stick","rota":true,"type":"disk","tran":"usb"},{"name":"loop0","size":9,"model":null,"rota":false,"type":"loop","tran":null}]}`
	if got := parseDisks(disks); !strings.HasSuffix(got, "SSD (Samsung)") {
		t.Errorf("disks = %q", got)
	}
	if got := parseCards(`00:02.0 "VGA compatible controller" "Intel" "UHD 620" -r07` + "\n" + `00:03.0 "Audio device" "Intel" "HD"`); got != "Intel UHD 620" {
		t.Errorf("cards = %q", got)
	}
}

func TestLinuxNetParsing(t *testing.T) {
	if got := parseWireless("Inter-| sta-|\n wlan0: 0000   58.  -52.  -256        0", "wlan0"); got != -52 {
		t.Errorf("signal = %d", got)
	}
	if got := parseBand("\tfreq: 5180.0"); got != "5 GHz" {
		t.Errorf("band = %q", got)
	}
}

func TestLinuxVersionSupport(t *testing.T) {
	list := "version,codename,series,created,release,eol,eol-server\n4.10,Warty Warthog,warty,2004-03-05,2004-10-20,2006-04-30\n24.04 LTS,Noble Numbat,noble,2023-10-26,2024-04-25,2029-05-31,2029-05-31\n"
	about := map[string]string{"PRETTY_NAME": "Ubuntu 24.04", "VERSION_ID": "24.04"}
	for year, want := range map[int]status{2026: good, 2030: bad} {
		if f := judgeLinuxVersion(about, list, time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)); f.Status != want {
			t.Errorf("%d gives %+v", year, f)
		}
	}
	if f := judgeLinuxVersion(about, "", time.Now()); f.Status != info {
		t.Errorf("without a list: %+v", f)
	}
}

func TestLinuxStartup(t *testing.T) {
	everyones, own := t.TempDir(), t.TempDir()
	entry := func(name, more string) string {
		return "[Desktop Entry]\nName=" + name + "\n" + more + "\n[Desktop Action x]\nName=Other\n"
	}
	writeFile(t, filepath.Join(everyones, "a.desktop"), entry("A", ""))
	writeFile(t, filepath.Join(everyones, "part.desktop"), entry("Part", "NoDisplay=true"))
	writeFile(t, filepath.Join(everyones, "kde.desktop"), entry("KDE", "OnlyShowIn=KDE;"))
	items, err := listStartup(everyones, own, "ubuntu:GNOME")
	if err != nil || len(items) != 1 || items[0].name != "A" || !items[0].on {
		t.Fatalf("items = %+v, %v", items, err)
	}
	if err := items[0].set(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	items, _ = listStartup(everyones, own, "ubuntu:GNOME")
	if len(items) != 1 || items[0].on {
		t.Errorf("still on: %+v", items)
	}
	if text := readText(filepath.Join(everyones, "a.desktop")); strings.Contains(text, "Hidden") {
		t.Error("changed the file that is for everyone")
	}
}

func TestLinuxTrash(t *testing.T) {
	trash, dir := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "a b.txt")
	for _, text := range []string{"one", "two"} {
		writeFile(t, path, text)
		if err := trashInto(trash, path, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if readText(filepath.Join(trash, "files", "a b.txt")) != "one" || readText(filepath.Join(trash, "files", "a b.2.txt")) != "two" {
		t.Error("a file in the Trash was lost")
	}
	if !strings.Contains(readText(filepath.Join(trash, "info", "a b.txt.trashinfo")), "a%20b.txt") {
		t.Error("the note doesn't say where it came from")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the file is still there")
	}
}

func TestLinuxFolders(t *testing.T) {
	got := listedFolders("/home/pat", map[string]string{"XDG_DOWNLOAD_DIR": "$HOME/Descargas", "XDG_MUSIC_DIR": "$HOME/"})
	if got[2] != "/home/pat/Descargas" || len(got) != 5 {
		t.Errorf("folders = %v", got)
	}
}

func TestParseSnaps(t *testing.T) {
	text := "Name Version Rev Tracking Publisher Notes\ncore24 1 2 latest canonical base\nspotify 1 2 latest spotify -\nsnapd 2 3 latest canonical snapd"
	if got := parseSnaps(text); len(got) != 1 || got[0] != "spotify (Snap)" {
		t.Errorf("snaps = %v", got)
	}
}
