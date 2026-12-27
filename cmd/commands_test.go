package cmd

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SEF-101/sef/internal/ui"
)

// commandTests has one real run for every command. TestEveryCommandIsTested
// fails when a new command is missing here.
var commandTests = map[string]func(*testing.T, sefRunner){
	"brand": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "brand"), "SOFTWARE & ELECTRONICS FIRM", "#5F98E7", "Anton")
		mustContain(t, sef.run(t, "brand", "blue"), "#5F98E7")
		if got := readClipboard(t); got != "#5F98E7" {
			t.Errorf("clipboard has %q", got)
		}
		logo := filepath.Join(t.TempDir(), "logo.svg")
		sef.run(t, "brand", "logo", "--out", logo)
		if saved, err := os.ReadFile(logo); err != nil || string(saved) != wordmarkSVG {
			t.Errorf("saved logo is wrong: %v", err)
		}
	},
	"checkup": func(t *testing.T, sef sefRunner) {
		out := sef.run(t, "checkup", "--all")
		mustContain(t, out, "Computer", "Last restart", "Disk", "Startup", "Security", "Firewall", "Memory", "Busiest apps", "Updates")
		mustNotContain(t, out, "Couldn't check", "Took too long", "powershell is working")
		short := sef.run(t, "checkup")
		mustContain(t, short, "good.", "sef checkup --all")
		mustNotContain(t, short, "✓", "Busiest apps    Nothing", "Fix any now?")
		mustContain(t, sef.run(t, "checkup", "battery"), "attery")
		page := filepath.Join(t.TempDir(), "page.html")
		sef.run(t, "checkup", "--client", "Pat Lee", "--no-open", "--out", page)
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(html), "For Pat Lee", "<h2>Security</h2>", "Last restart")
	},
	"clean": func(t *testing.T, sef sefRunner) {
		code := t.TempDir()
		modules := filepath.Join(code, "old", "node_modules")
		writeFile(t, filepath.Join(modules, "a", "index.js"), "x")
		project := filepath.Join(code, "old", "package.json")
		writeFile(t, project, "{}")
		old := time.Now().AddDate(0, 0, -60)
		if err := os.Chtimes(project, old, old); err != nil {
			t.Fatal(err)
		}
		settings, err := json.Marshal(map[string]any{"project_dirs": []string{code}})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, sef.configPath(), string(settings))

		mustContain(t, sef.run(t, "clean", "--dry-run"), modules, "nothing was deleted")
		if _, err := os.Stat(modules); err != nil {
			t.Fatal("a dry run deleted files")
		}
		mustContain(t, sef.run(t, "clean", "--yes"), "Freed")
		if _, err := os.Stat(modules); !os.IsNotExist(err) {
			t.Fatal("old node_modules are still there")
		}
		if _, err := os.Stat(project); err != nil {
			t.Fatal("clean deleted the project itself")
		}
	},
	"config": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "config"), sef.configPath())
		if _, err := os.Stat(sef.configPath()); err != nil {
			t.Fatal(err)
		}
	},
	"convert": func(t *testing.T, sef sefRunner) {
		dir := t.TempDir()
		heic, err := os.ReadFile(filepath.Join("testdata", "upright.heic"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "photo.heic"), string(heic))
		sef.run(t, "setup", "ffmpeg", "--yes") // for HEIC on Windows, and to make a video
		if runtime.GOOS == "linux" {
			sef.run(t, "setup", "heic", "--yes")
		}
		sef.run(t, "convert", filepath.Join(dir, "*.heic"))
		sef.run(t, "convert", filepath.Join(dir, "photo.heic"), "--to", "png")
		sef.run(t, "shrink", filepath.Join(dir, "photo.jpg"), "--under", "20KB")
		for _, name := range []string{"photo.jpg", "photo.png", "photo-small.jpg"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			picture, _, _, err := openPicture(data)
			if err != nil {
				t.Fatal(err)
			}
			// It was taken sideways, with red on the left. Upright, red is on top.
			w, h := picture.Bounds().Dx(), picture.Bounds().Dy()
			if r, _, b, _ := picture.At(w/2, h/8).RGBA(); w*3 != h*2 || r < 0xC000 || b > 0x4000 {
				t.Errorf("%s came out wrong: %d by %d", name, w, h)
			}
		}
		sef.run(t, "convert", filepath.Join(dir, "photo.heic"), filepath.Join(dir, "photo.png"), "--to", "pdf")
		if pdf, err := os.ReadFile(filepath.Join(dir, "photo.pdf")); err != nil || !strings.HasPrefix(string(pdf), "%PDF") {
			t.Errorf("the PDF is wrong: %v", err)
		}

		ffmpeg, err := findFFmpeg()
		if err != nil {
			t.Fatal(err)
		}
		video := filepath.Join(dir, "clip.mov")
		if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=1",
			"-c:v", "mpeg4", video).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		sef.run(t, "convert", video)
		about, _ := exec.Command(ffmpeg, "-hide_banner", "-i", filepath.Join(dir, "clip.mp4")).CombinedOutput()
		mustContain(t, string(about), "h264", "1280x720")
	},
	"battery": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "battery"), "attery") // GitHub's machines have none
	},
	"crashes": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "windows" {
			// Crash something for real and wait for Windows to write it down.
			exec.Command("powershell", "-NoProfile", "-Command", "[Environment]::FailFast('sef test')").Run()
			for range 20 {
				if strings.Contains(sef.run(t, "crashes", "--days", "1"), "powershell") {
					return
				}
				time.Sleep(time.Second)
			}
			t.Fatal("the crash never showed up")
		}
		if runtime.GOOS == "linux" {
			asRoot(t, "mkdir -p /var/crash && touch /var/crash/_usr_bin_broken-app.1000.crash")
			mustContain(t, sef.run(t, "crashes"), "broken-app", "crashed once, last today")
			return
		}
		report := `{"app_name":"Broken App","timestamp":"` + time.Now().Format("2006-01-02 15:04:05.00 -0700") + `","platform":1,"is_first_party":0,"bug_type":"309","name":"Broken App"}` + "\n{}\n"
		for _, n := range []string{"1", "2", "3"} {
			writeFile(t, filepath.Join(sef.home, "Library/Logs/DiagnosticReports", "Broken App-"+n+".ips"), report)
		}
		mustContain(t, sef.run(t, "crashes"), "Broken App", "crashed 3 times, last today", "sef upgrade")
	},
	"history": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "history"), "No checkups saved yet")
		file := filepath.Join(filepath.Dir(sef.configPath()), "checkups.json")
		old, err := json.Marshal([]pastCheckup{{When: time.Now().AddDate(0, -3, 0), By: "report",
			Rows: []finding{{Name: "Disk", Value: "1 GB free of 2 GB", Status: bad}}}})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, file, string(old))
		mustContain(t, sef.run(t, "checkup"), "To see what changed since", "sef history")
		mustContain(t, sef.run(t, "history"), "   1. ", "   2. ", "before  1 GB free of 2 GB")
		mustContain(t, sef.run(t, "history", "2"), "saved by sef report", "1 GB free of 2 GB")
		page := filepath.Join(t.TempDir(), "report.html")
		sef.run(t, "report", "--no-open", "--out", page)
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(html), "<h2>Since ", "1 GB free of 2 GB")
		mustContain(t, sef.run(t, "history", "--clear", "--yes"), "Deleted 3 saved checkups")
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Error("the checkups are still there")
		}
	},
	"move": func(t *testing.T, sef sefRunner) {
		page := filepath.Join(t.TempDir(), "move.html")
		mustContain(t, sef.run(t, "move", "--client", "Pat Lee", "--no-open", "--out", page), "sef setup ", "By hand", "Easy to forget")
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(html), "<h1>Moving to a new computer</h1>", "For Pat Lee", "sef setup ")
	},
	"wipe": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "wipe", "--list"), "Disk encryption", "Save your files", "Erase it")
		mustContain(t, sef.runWith(t, "y\n", "wipe"), "Not ready to erase yet", "Save your sign-ins")
		mustContain(t, sef.runWith(t, strings.Repeat("y\n", 12), "wipe", "--no-open"), "Erase it")
	},
	"net": func(t *testing.T, sef sefRunner) {
		out := sef.run(t, "net")
		mustContain(t, out, "Mbps down", "The connection works")
	},
	"repair": func(t *testing.T, sef sefRunner) {
		for _, f := range fixes {
			t.Run(f.name, func(t *testing.T) {
				if f.name == "apt" { // Linux may be installing its own updates right now
					asRoot(t, "timeout 300 sh -c 'while fuser -s /var/lib/dpkg/lock-frontend /var/lib/apt/lists/lock; do sleep 1; done'")
				}
				mustContain(t, sef.run(t, "repair", f.name), "✓ "+f.name)
			})
		}
	},
	"report": func(t *testing.T, sef sefRunner) {
		path := filepath.Join(t.TempDir(), "report.html")
		sef.run(t, "report", "--client", "Pat Lee", "--net", "--no-open", "--out", path)
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(page), "For Pat Lee", "This computer", "<h2>Security</h2>", "Disk encryption", "Network", "</html>")
		mustNotContain(t, string(page), "Local address")
	},
	"security": func(t *testing.T, sef sefRunner) {
		out := sef.run(t, "security", "--all")
		mustContain(t, out, "System", "Disk encryption", "Firewall", "Auto updates", "Screen lock", "Remote access")
		mustNotContain(t, out, "Couldn't check", "Took too long")
	},
	"secure": func(t *testing.T, sef sefRunner) {
		// GitHub's machines come with plenty turned off.
		problems := []string{"! Firewall", "! Auto updates"}
		if runtime.GOOS == "windows" {
			problems = []string{"! Sign-in", "Change prompts  Programs can", "Remote Desktop"}
		} else if runtime.GOOS == "linux" {
			asRoot(t, `ufw disable; echo 'APT::Periodic::Unattended-Upgrade "0";' > /etc/apt/apt.conf.d/20auto-upgrades; systemctl start ssh`)
			problems = append(problems, "SSH turned on")
			// Other tests install things, so keep the system from doing that at the same time.
			defer asRoot(t, "systemctl stop apt-daily.timer apt-daily-upgrade.timer apt-daily.service apt-daily-upgrade.service")
		}
		mustContain(t, sef.run(t, "secure", "--dry-run"), "nothing was changed")
		mustContain(t, sef.runWith(t, "", "secure"), "Nothing about security was changed")
		before := sef.run(t, "security")
		mustContain(t, before, problems...)
		// Picking a number after a checkup fixes that one and leaves the others.
		pick := map[string]string{"windows": "Sign-in"}[runtime.GOOS]
		if pick == "" {
			pick = "Firewall"
		}
		number := regexp.MustCompile(`(\d+)\. ! ` + pick).FindStringSubmatch(sef.runWith(t, "", "checkup", "security", "--ask"))
		if number == nil {
			t.Fatal("nothing to pick")
		}
		mustContain(t, sef.runWith(t, number[1]+"\ny\n\n", "checkup", "security", "--ask"), "Fixed 1 of 1", "Any others?")
		after := sef.run(t, "security")
		mustNotContain(t, after, "! "+pick)
		mustContain(t, after, "sef secure")
		// Two answers, for the fixes that --yes doesn't cover.
		mustContain(t, sef.runWith(t, "y\ny\n", "secure", "--yes"), "Checking again", "Fixed ")
		mustNotContain(t, sef.run(t, "security"), problems...)
	},
	"specs": func(t *testing.T, sef sefRunner) {
		page := filepath.Join(t.TempDir(), "specs.html")
		mustContain(t, sef.run(t, "specs", "--copy", "--client", "Pat Lee", "--no-open", "--out", page),
			"Computer", "Processor", "Memory", "Storage", "System", "Copied")
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(html), "<h1>Computer specs</h1>", "For Pat Lee", "Processor")
		mustNotContain(t, string(html), "Everything looks good")
	},
	"upgrade": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "windows" {
			if out, err := exec.Command("winget", "install", "--id", "jqlang.jq", "--exact", "--version", "1.7.1", "--source", "winget",
				"--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity").CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		}
		waiting := sef.run(t, "upgrade", "--dry-run")
		small := ""
		for _, name := range []string{"jq", "yq", "xcbeautify", "GitHub CLI", "swiftlint", "zstd", "xz", "lz4", "git-lfs", "pkgconf", "unxip", "ca-certificates"} {
			if strings.Contains(waiting, ". "+name+" ") {
				small = name
				break
			}
		}
		if small == "" {
			if runtime.GOOS == "windows" {
				t.Fatal("the old jq isn't listed")
			}
			t.Log("nothing small to update on this machine")
			return
		}
		sef.runWith(t, "\n", "upgrade", small)
		mustContain(t, sef.run(t, "upgrade", "--dry-run"), ". "+small+" ") // Enter means none
		mustContain(t, sef.run(t, "upgrade", small, "--yes"), "Updated 1 of 1")
		mustNotContain(t, sef.run(t, "upgrade", "--dry-run"), ". "+small+" ")
	},
	"setup": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "setup", "--save", "Office", "chrome", "putty", "keka"), "Saved office", "sef setup chrome putty keka")
		mustContain(t, sef.run(t, "setup", "--bundles"), "office", "chrome putty keka")
		// Keka is only for Mac and PuTTY only for Windows.
		mustContain(t, sef.run(t, "setup", "--bundle", "office", "--dry-run"), "Skipping", "This installs 1 app")
		mustContain(t, sef.run(t, "setup", "--forget", "office"), "Deleted office")
		mustContain(t, sef.run(t, "setup", "--bundles"), "No bundles yet")

		mustContain(t, sef.run(t, "setup", "--list"), "chrome", "Browsers")
		checkPackageNames(t)

		// One app for real. No other test installs it, so the dry run always has it to do.
		app := "keka"
		if runtime.GOOS == "windows" {
			app = "putty"
		} else if runtime.GOOS == "linux" {
			app = "putty"
			// This one comes from Flathub, and its files are small.
			mustContain(t, sef.run(t, "setup", "dropbox", "--yes"), "Installed 1 of 1")
			mustContain(t, sef.run(t, "setup", "dropbox", "--yes"), "already installed")
		}
		mustContain(t, sef.run(t, "setup", "chrome", app, "--dry-run"), "Dry run")
		mustContain(t, sef.run(t, "setup", app, "--yes"), "Installed 1 of 1", "sef setup "+app)
		mustContain(t, sef.run(t, "setup", app, "--yes"), "already installed", "Nothing to install")
		// Away again, with the system's own installer.
		mustContain(t, sef.run(t, "remove", app, "--yes"), "✓ Done")
		mustContain(t, sef.run(t, "setup", app, "--dry-run"), "This installs 1 app")
		if runtime.GOOS == "linux" {
			mustContain(t, sef.run(t, "remove", "dropbox", "--yes"), "✓ Done")
			mustContain(t, sef.run(t, "setup", "dropbox", "--dry-run"), "This installs 1 app")
		}
	},
	"live": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "live"), "Processor", "Memory", "Disk ", "Internet", "Busiest apps", "%", "/s")
	},
	"search": func(t *testing.T, sef sefRunner) {
		// The whole computer, with nothing to say where the file is.
		file := filepath.Join(t.TempDir(), "Zebra Quilt 4821.oddtype")
		writeFile(t, file, "x")
		mustContain(t, sef.run(t, "search", "quilt", "zebra"), "Zebra Quilt 4821.oddtype", "1 found.")
		start := time.Now()
		mustContain(t, sef.run(t, "search", "*.ODDTYPE"), "Zebra Quilt 4821.oddtype")
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("a second search took %v, so it didn't use the saved list", took)
		}
		mustContain(t, sef.run(t, "search", "quilt", "--in", filepath.Dir(file)), file, "1 found.")
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		mustContain(t, sef.run(t, "search", "zebra quilt 4821"), "Nothing is called that")
	},
	"awake": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "linux" {
			// Linux wants someone signed in at the screen, or root. GitHub's machines only have root.
			asRoot := filepath.Join(t.TempDir(), "sef")
			writeFile(t, asRoot, "#!/bin/sh\nexec sudo '"+sef.binary+"' \"$@\"\n")
			if err := os.Chmod(asRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			sef.binary = asRoot
		}
		mustContain(t, sef.run(t, "awake", "2s"), "Keeping the computer awake until", "It can sleep again.")
		// The command it waits for asks the system what is keeping it awake.
		ask, want := []string{"pmset", "-g", "assertions"}, "caffeinate asserting"
		switch runtime.GOOS {
		case "windows":
			ask, want = []string{"powercfg", "/requests"}, "sef"
		case "linux":
			ask, want = []string{"systemd-inhibit", "--list"}, "sef awake"
		}
		mustContain(t, sef.run(t, append([]string{"awake", "--"}, ask...)...), want)
		after, err := exec.Command(ask[0], ask[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, after)
		}
		mustNotContain(t, string(after), want)
	},
	"open": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "linux" {
			asRoot(t, "apt-get update -qq; apt-get install -y -qq gnome-system-monitor")
		}
		mustContain(t, sef.run(t, "open"), "tasks", "To open one: sef open wifi")
		mustContain(t, sef.run(t, "open", "task", "manager"), "Opened tasks")
		for _, p := range placesHere() {
			mustContain(t, sef.run(t, "open", p.name), "Opened "+p.name)
		}
	},
	"restart": func(t *testing.T, sef sefRunner) {
		// Really restarting would end the test.
		for _, way := range restartWays() {
			mustContain(t, sef.run(t, "restart", way.name, "--dry-run"), "nothing was restarted", way.shown)
			mustContain(t, sef.runWith(t, "n\n", "restart", way.name), way.ask, "Nothing was restarted.")
		}
	},
	"wake": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "wake"), "No computers are saved yet")
		mustContain(t, sef.run(t, "wake", "--this"), "Hardware", "Can be woken", "sef wake --save office")
		mustContain(t, sef.run(t, "wake", "--save", "office", "3C-22-FB-01-02-03", "192.0.2.20"), "Saved office (3c:22:fb:01:02:03)")
		mustContain(t, sef.run(t, "wake"), "office", "192.0.2.20", "To turn one on")
		mustContain(t, sef.run(t, "wake", "Office", "--no-wait"), "Asked office to wake up.")
		mustContain(t, sef.run(t, "wake", "--forget", "office"), "Forgot office.")
		mustContain(t, sef.run(t, "wake"), "No computers are saved yet")
	},
	"watch": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "watch", "--last"), "Nothing was watched yet")
		mustContain(t, sef.run(t, "watch", "--for", "12s"), "Watching since", "Watched for 12 seconds.")
		mustContain(t, sef.run(t, "watch", "--last"), "Watched for 12 seconds.")
	},
	"score": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "score"), "One core", "All cores", "Disk", "Score: ", "M4")
	},
	"text": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "linux" {
			sef.run(t, "setup", "ocr", "--yes")
		}
		dir := t.TempDir()
		page, notes := filepath.Join(dir, "page.png"), filepath.Join(dir, "notes.txt")
		writeFile(t, page, string(writing(t, "Invoice 4821 for Pat Lee", "Total due 1250 dollars")))
		mustContain(t, sef.run(t, "text", page), "Invoice 4821 for Pat Lee", "Total due 1250 dollars", "Copied.")
		if got := readClipboard(t); strings.Join(strings.Fields(got), " ") != "Invoice 4821 for Pat Lee Total due 1250 dollars" {
			t.Errorf("clipboard has %q", got)
		}
		// Accents and other alphabets too.
		if err := ui.Copy("José 日本 1€"); err != nil {
			t.Error(err)
		}
		if got := readClipboard(t); got != "José 日本 1€" {
			t.Errorf("clipboard has %q", got)
		}
		sef.run(t, "text", page, "--out", notes)
		saved, err := os.ReadFile(notes)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(saved), "4821")
		blank := filepath.Join(dir, "blank.png")
		writeFile(t, blank, string(writing(t, "")))
		mustContain(t, sef.run(t, "text", blank), "No text found")
	},
	"transcribe": func(t *testing.T, sef sefRunner) {
		speech, code, err := fetch("https://raw.githubusercontent.com/ggml-org/whisper.cpp/b5907/samples/jfk.wav", retryWait)
		if err != nil || code != http.StatusOK {
			t.Fatal(code, err)
		}
		dir := t.TempDir()
		recording := filepath.Join(dir, "speech.wav")
		writeFile(t, recording, string(speech))
		sef.run(t, "setup", "ffmpeg", "--yes")
		mustContain(t, sef.run(t, "transcribe", recording), "Nothing was downloaded") // no answer means no
		mustContain(t, sef.run(t, "transcribe", recording, "--yes"), "Saved")
		text, err := os.ReadFile(filepath.Join(dir, "speech.txt"))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s", text)
		mustContain(t, strings.ToLower(strings.Join(strings.Fields(string(text)), " ")), "ask not what your country can do for you")

		// A video needs its sound taken out, and by now everything is here.
		ffmpeg, err := findFFmpeg()
		if err != nil {
			t.Fatal(err)
		}
		video := filepath.Join(dir, "clip.mp4")
		if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=blue:size=320x240:rate=10", "-i", recording,
			"-shortest", "-c:v", "mpeg4", "-c:a", "aac", video).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		mustNotContain(t, sef.run(t, "transcribe", video, "--subtitles"), "Download")
		subtitles, err := os.ReadFile(filepath.Join(dir, "clip.srt"))
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(subtitles), "-->", "country")
	},
	"tidy": func(t *testing.T, sef sefRunner) {
		// It only works inside the home folder, which Windows won't let a test pretend about.
		home := sef.home
		if runtime.GOOS == "windows" {
			var err error
			if home, err = os.UserHomeDir(); err != nil {
				t.Fatal(err)
			}
		}
		dir, err := os.MkdirTemp(home, "messy")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		for _, name := range []string{"photo.JPG", "bill.pdf", "setup.exe", "odd.xyz"} {
			writeFile(t, filepath.Join(dir, name), name)
		}
		mustContain(t, sef.run(t, "tidy", dir, "--dry-run"), "photo.JPG", "1 other file will stay", "nothing was moved")
		mustContain(t, sef.run(t, "tidy", dir, "--yes"), "Moved 3 files")
		for _, name := range []string{"Pictures/photo.JPG", "Documents/bill.pdf", "Installers/setup.exe", "odd.xyz"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Error(err)
			}
		}
		mustContain(t, sef.run(t, "tidy", "--undo", "--yes"), "Put back 3 files")
		if left, _ := os.ReadDir(dir); len(left) != 4 {
			t.Errorf("left %v", left)
		}
	},
	"qr": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "qr", "example.com"), "Opens https://example.com", "█")
		file := filepath.Join(t.TempDir(), "wifi.png")
		out := sef.runWith(t, "secret123\n", "qr", "--wifi", "Pat's House", "--out", file)
		mustContain(t, out, "Joins the Wi-Fi network Pat's House", "Saved")
		mustNotContain(t, out, "secret123")
		if data, err := os.ReadFile(file); err != nil || !strings.HasPrefix(string(data), "\x89PNG") {
			t.Errorf("the picture is wrong: %v", err)
		}
	},
	"remove": func(t *testing.T, sef sefRunner) {
		switch runtime.GOOS {
		case "darwin":
			app := filepath.Join(sef.home, "Applications/Sef Pretend.app")
			writeFile(t, filepath.Join(app, "Contents/Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.sef.pretend</string></dict></plist>`)
			settings := filepath.Join(sef.home, "Library/Preferences/com.sef.pretend.plist")
			writeFile(t, settings, "x")
			mustContain(t, sef.run(t, "remove", "sef pretend", "--dry-run"), settings[len(sef.home):], "nothing was removed")
			mustContain(t, sef.runWith(t, "y\nn\n", "remove", "sef pretend"), "✓ Done", "Left them in place")
			if _, err := os.Stat(app); !os.IsNotExist(err) {
				t.Error("the app is still there")
			}
			if _, err := os.Stat(settings); err != nil {
				t.Error("the settings went without a yes: ", err)
			}
			writeFile(t, filepath.Join(app, "Contents/Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.sef.pretend</string></dict></plist>`)
			mustContain(t, sef.run(t, "remove", "sef pretend", "--yes", "--data"), "Moved 1 of 1")
			if _, err := os.Stat(settings); !os.IsNotExist(err) {
				t.Error("the settings are still there")
			}
		case "windows":
			sef.run(t, "setup", "everything", "--yes")
			settings := filepath.Join(sef.home, "Everything") // AppData, for this test
			writeFile(t, filepath.Join(settings, "Everything.ini"), "x")
			mustContain(t, sef.run(t, "remove", "everything", "--dry-run"), settings)
			mustContain(t, sef.run(t, "remove", "everything", "--yes", "--data"), "✓ Done")
			if _, err := os.Stat(settings); !os.IsNotExist(err) {
				t.Error("the settings are still there")
			}
		case "linux":
			sef.run(t, "setup", "ocr", "--yes")
			mustContain(t, sef.run(t, "remove", "ocr", "--yes"), "✓ Done")
			if _, err := exec.LookPath("tesseract"); err == nil {
				t.Error("it's still there")
			}
			// Half the system needs this one.
			out, err := exec.Command(sef.binary, "remove", "python", "--yes").CombinedOutput()
			t.Logf("%s", out)
			if err == nil {
				t.Error("removed Python")
			}
			if !strings.Contains(string(out), "apt won't remove it") {
				mustContain(t, string(out), "would also remove")
			}
		}
	},
	"shrink": func(t *testing.T, sef sefRunner) {
		dir := t.TempDir()
		jpg := filepath.Join(dir, "photo.jpg")
		writeFile(t, jpg, string(asJPEG(t, photo(3000, 2000), 98)))
		sef.run(t, "shrink", filepath.Join(dir, "*.jpg"))
		if _, err := os.Stat(filepath.Join(dir, "photo-small.jpg")); err != nil {
			t.Error(err)
		}

		sef.run(t, "setup", "ffmpeg", "--yes")
		ffmpeg, err := findFFmpeg()
		if err != nil {
			t.Fatal(err)
		}
		// An upright video, like a phone makes.
		video := filepath.Join(dir, "clip.mov")
		if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=2160x3840:rate=30:duration=2",
			"-c:v", "libx264", "-preset", "ultrafast", "-b:v", "40M", "-pix_fmt", "yuv420p", video).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		mustContain(t, sef.run(t, "shrink", video, "--under", "2MB"), "clip-small.mp4")
		info, err := os.Stat(filepath.Join(dir, "clip-small.mp4"))
		if err != nil || info.Size() > 2_000_000 {
			t.Errorf("video: %v", err)
		}
		about, _ := exec.Command(ffmpeg, "-hide_banner", "-i", filepath.Join(dir, "clip-small.mp4")).CombinedOutput()
		t.Logf("%s", about)
		mustContain(t, string(about), "h264")
	},
	"space": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "space"), "free of", "Taking the most space", "total", "what grew since today")
		// Not t.TempDir: on Windows that is in AppData, where files aren't personal.
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(home, "sef-space-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		video := filepath.Join(dir, "clips", "video.mov")
		writeFile(t, video, strings.Repeat("x", 200_000))
		mustContain(t, sef.run(t, "space", dir), "clips", video, "Biggest files of yours")
		if _, err := os.Stat(video); err != nil {
			t.Fatal("space changed a file: ", err)
		}

		same := strings.Repeat("x", 1_200_000)
		first, second := filepath.Join(dir, "first.mov"), filepath.Join(dir, "second.mov")
		writeFile(t, first, same)
		writeFile(t, second, same)
		mustContain(t, sef.run(t, "space", dir, "--old"), "No big files")
		mustContain(t, sef.runWith(t, "2\ny\n", "space", dir, "--duplicates", "--trash"), "2 copies", "Moved 1 file")
		if _, err := os.Stat(first); err != nil {
			t.Error("the copy to keep is gone: ", err)
		}
		if _, err := os.Stat(second); !os.IsNotExist(err) {
			t.Error("the picked copy is still there")
		}
		// It must be in the Trash, not deleted for good.
		look := exec.Command("sh", "-c", "ls ~/.Trash")
		if runtime.GOOS == "windows" {
			look = exec.Command("powershell", "-NoProfile", "-Command",
				"(New-Object -ComObject Shell.Application).Namespace(10).Items() | ForEach-Object { $_.ExtendedProperty('System.ItemNameDisplay'); $_.Path; $_.Name }")
		} else if runtime.GOOS == "linux" {
			look = exec.Command("sh", "-c", "cd '"+sef.home+"/.local/share/Trash' && ls files && cat info/*")
		}
		inTrash, err := look.CombinedOutput()
		t.Logf("in the Trash:\n%s", inTrash)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(inTrash), "second")
	},
	"startup": func(t *testing.T, sef sefRunner) {
		var names []string
		if runtime.GOOS == "windows" {
			// One of each kind: registry, 32-bit, shortcut and Store.
			setup := exec.Command("powershell", "-NoProfile", "-Command", `
$ErrorActionPreference = 'Stop'
$run = 'Microsoft/Windows/CurrentVersion/Run'
New-Item -Force HKCU:/Software/$run | Out-Null
Set-ItemProperty HKCU:/Software/$run 'Sef User' 'notepad.exe'
Set-ItemProperty HKLM:/Software/$run 'Sef Everyone' 'notepad.exe'
Set-ItemProperty HKLM:/Software/WOW6432Node/$run 'Sef Old' 'notepad.exe'
$store = 'HKCU:/Software/Classes/Local Settings/Software/Microsoft/Windows/CurrentVersion/AppModel/SystemAppData/SEF.SefStore_abc/Task'
New-Item -Force $store | Out-Null
Set-ItemProperty $store State 2 -Type DWord`)
			if out, err := setup.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			writeFile(t, filepath.Join(sef.home, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "Sef Shortcut.lnk"), "x")
			names = []string{"Sef User", "Sef Everyone", "Sef Old", "Sef Shortcut", "SefStore"}
		} else if runtime.GOOS == "linux" {
			entry := func(name string) string { return "[Desktop Entry]\nType=Application\nName=" + name + "\nExec=true\n" }
			writeFile(t, filepath.Join(sef.home, ".config/autostart/user.desktop"), entry("Sef User"))
			writeFile(t, filepath.Join(sef.home, ".local/share/applications/added.desktop"), entry("Sef Added"))
			asRoot(t, "mkdir -p /etc/xdg/autostart && printf '"+strings.ReplaceAll(entry("Sef Everyone"), "\n", "\\n")+"' > /etc/xdg/autostart/sef-everyone.desktop")
			mustContain(t, sef.run(t, "startup", "on", "Sef Added"), "Sef Added will open")
			names = []string{"Sef User", "Sef Everyone", "Sef Added"}
		} else {
			writeFile(t, filepath.Join(sef.home, "Library", "LaunchAgents", "com.sef.test.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>Label</key><string>com.sef.test</string>
<key>Program</key><string>/usr/bin/sef-agent</string><key>RunAtLoad</key><true/></dict></plist>`)
			mustContain(t, sef.run(t, "startup", "on", "/System/Applications/Calculator.app"), "Calculator will open")
			names = []string{"sef-agent", "Calculator"}
		}
		isOn := func(name string) bool {
			on, _, _ := strings.Cut(sef.run(t, "startup"), "Turned off")
			return strings.Contains(on, "  "+name+" ")
		}
		for _, name := range names {
			if !isOn(name) {
				t.Errorf("%s should start on", name)
			}
			mustContain(t, sef.run(t, "startup", "off", name), name+" won't open")
			if isOn(name) {
				t.Errorf("%s is still on", name)
			}
			if name == "Calculator" {
				name = "/System/Applications/Calculator.app" // not in /Applications, so it needs the full path
			}
			mustContain(t, sef.run(t, "startup", "on", name), "will open at startup")
		}
	},
	"tuneup": func(t *testing.T, sef sefRunner) {
		t.Setenv("USERPROFILE", sef.home)
		t.Setenv("LocalAppData", sef.home)
		cache := filepath.Join(sef.home, ".npm", "_cacache", "x")
		if runtime.GOOS == "windows" {
			cache = filepath.Join(sef.home, "npm-cache", "_cacache", "x")
		}
		writeFile(t, cache, strings.Repeat("x", 500_000))
		old := filepath.Join(sef.home, "Movies", "private name.mov")
		writeFile(t, old, strings.Repeat("x", 2_000_000))
		when := time.Now().AddDate(-3, 0, 0)
		if err := os.Chtimes(old, when, when); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" {
			c := exec.Command("powershell", "-NoProfile", "-Command", "(Get-Item $env:SEF_OLD).CreationTime = '2020-01-01'")
			c.Env = append(os.Environ(), "SEF_OLD="+old)
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		}
		page := filepath.Join(t.TempDir(), "tuneup.html")

		mustContain(t, sef.run(t, "tuneup", "--dry-run"), "private name.mov", "nothing was changed")
		// With no answers, nothing may change.
		sef.runWith(t, "", "tuneup", "--no-open", "--out", filepath.Join(t.TempDir(), "none.html"))
		for _, path := range []string{cache, old} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal("changed without a yes: ", err)
			}
		}

		// Clear caches, move file 1, confirm, turn nothing off.
		sef.runWith(t, "y\n1\ny\n\n", "tuneup", "--client", "Pat Lee", "--no-open", "--out", page)
		for _, path := range []string{cache, old} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("%s is still there", path)
			}
		}
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, string(html), "Computer tune-up", "For Pat Lee", "Cleared", "Moved 1 old file", "<h2>Security</h2>")
		mustNotContain(t, string(html), "private name", "Nothing was changed")
	},
	"uninstall": func(t *testing.T, sef sefRunner) {
		t.Setenv("LocalAppData", sef.home)
		t.Setenv("ZDOTDIR", sef.home)
		program := filepath.Join(sef.home, ".local", "bin", "sef")
		if runtime.GOOS == "windows" {
			program = filepath.Join(sef.home, "Programs", "sef", "sef.exe")
		}
		data, err := os.ReadFile(sef.binary)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, program, string(data))
		if err := os.Chmod(program, 0o755); err != nil {
			t.Fatal(err)
		}
		powershell := func(script string) string {
			c := exec.Command("powershell", "-NoProfile", "-Command", script)
			c.Env = append(os.Environ(), "SEF_DIR="+filepath.Dir(program))
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			return string(out)
		}
		const readPath = "(Get-Item HKCU:/Environment).GetValue('Path', '', 'DoNotExpandEnvironmentNames')"
		if runtime.GOOS == "windows" {
			powershell("Set-ItemProperty HKCU:/Environment Path ('%USERPROFILE%/keep;' + $env:SEF_DIR) -Type ExpandString")
		}
		installed := sefRunner{program, sef.home}
		installed.run(t, "config")
		scan := filepath.Join(filepath.Dir(sef.configPath()), "space.json")
		writeFile(t, scan, "{}")
		checkups := filepath.Join(filepath.Dir(scan), "checkups.json")
		writeFile(t, checkups, "[]")
		tidied := filepath.Join(filepath.Dir(scan), "tidy.json")
		writeFile(t, tidied, "[]")
		watched := filepath.Join(filepath.Dir(scan), "watch.txt")
		writeFile(t, watched, "x")
		cache := filepath.Join(sef.home, ".cache", "sef")
		switch runtime.GOOS {
		case "darwin":
			cache = filepath.Join(sef.home, "Library", "Caches", "sef")
		case "windows":
			cache = filepath.Join(sef.home, "sef")
		}
		writeFile(t, filepath.Join(cache, "files.list"), "x")

		installed.run(t, "uninstall", "--dry-run")
		for _, path := range []string{program, sef.configPath()} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal("a dry run removed something: ", err)
			}
		}
		mustContain(t, installed.run(t, "uninstall", "--yes"), "sef is uninstalled")
		for _, path := range []string{program, sef.configPath(), scan, checkups, tidied, watched, cache, filepath.Dir(scan)} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("%s is still there", path)
			}
		}
		if runtime.GOOS == "windows" {
			if got := strings.TrimSpace(powershell(readPath)); got != "%USERPROFILE%/keep" {
				t.Errorf("PATH is now %q", got)
			}
			time.Sleep(5 * time.Second)
			if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "sef-uninstalled-*.exe")); len(left) > 0 {
				t.Errorf("left behind %v", left)
			}
		}
	},
	"update": func(t *testing.T, sef sefRunner) {
		if runtime.GOOS == "linux" {
			// The first release for Linux can't update from one that has nothing for it.
			answer, err := http.Head(releasesURL + "/latest/download/" + assetName())
			if err != nil {
				t.Fatal(err)
			}
			if answer.StatusCode == http.StatusNotFound {
				t.Skip("the newest release doesn't have Linux yet")
			}
		}
		// An old copy must replace itself with the newest published release.
		old := sefRunner{buildSef(t, "0.0.1"), sef.home}
		mustContain(t, old.run(t, "update"), "Updated 0.0.1")
		mustNotContain(t, old.run(t, "--version"), "0.0.1")
	},
}

// checkPackageNames makes sure Homebrew or winget knows every app on the checklist,
// since they rename and drop some.
func checkPackageNames(t *testing.T) {
	t.Helper()
	slots := make(chan struct{}, 6)
	var wait sync.WaitGroup
	for _, app := range availableApps() {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if runtime.GOOS == "windows" {
				var out []byte
				var err error
				for range 3 {
					show := exec.Command("winget", "show", "--id", app.winget, "--exact", "--source", "winget",
						"--accept-source-agreements", "--disable-interactivity")
					out, err = show.CombinedOutput()
					// This code means winget itself broke, which happens now and then. An app
					// that's gone has another code, so it still fails right away.
					if err == nil || uint32(show.ProcessState.ExitCode()) != 0x8A150001 {
						break
					}
					time.Sleep(2 * time.Second)
				}
				if err != nil {
					t.Errorf("winget doesn't have %s: %v\n%s", app.winget, err, lastLines(string(out), 2))
				}
				return
			}
			if runtime.GOOS == "linux" {
				if !onFlathub(app.linux) {
					if err := exec.Command("apt-cache", "show", app.linux).Run(); err != nil {
						t.Errorf("apt doesn't have %s: %v", app.linux, err)
					}
					return
				}
				if _, code, err := fetch("https://flathub.org/api/v2/appstream/"+app.linux, retryWait); err != nil || code != http.StatusOK {
					t.Errorf("Flathub doesn't have %s: %d, %v", app.linux, code, err)
				}
				return
			}
			kind := "cask"
			if app.command != "" {
				kind = "formula"
			}
			page, code, err := fetch("https://formulae.brew.sh/api/"+kind+"/"+url.PathEscape(app.brew)+".json", retryWait)
			if err != nil || code != http.StatusOK {
				t.Errorf("Homebrew doesn't have %s: %d, %v", app.brew, code, err)
				return
			}
			var about struct{ Deprecated, Disabled bool }
			if err := json.Unmarshal(page, &about); err != nil || about.Disabled {
				t.Errorf("Homebrew doesn't have %s: %v", app.brew, err)
			} else if about.Deprecated {
				t.Logf("Homebrew will drop %s soon", app.brew)
			}
		})
	}
	wait.Wait()
}

// retryWait is how long fetch gives a site that's down before asking again.
const retryWait = 10 * time.Second

// fetch downloads something for a test. A site that's briefly down gets two more tries,
// but an answer such as "not found" counts right away.
func fetch(url string, wait time.Duration) (body []byte, code int, err error) {
	client := &http.Client{Timeout: time.Minute}
	for try := range 3 {
		if try > 0 {
			time.Sleep(wait)
		}
		var answer *http.Response
		if answer, err = client.Get(url); err != nil {
			continue
		}
		code = answer.StatusCode
		body, err = io.ReadAll(answer.Body)
		answer.Body.Close()
		if err == nil && code < 500 && code != http.StatusTooManyRequests {
			break
		}
	}
	return body, code, err
}

func TestFetchTriesAgain(t *testing.T) {
	asked := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		switch {
		case r.URL.Path == "/gone":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/down" || asked[r.URL.Path] < 3:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			fmt.Fprint(w, "hello")
		}
	}))
	defer server.Close()
	for path, want := range map[string]struct{ code, asked int }{"/busy": {200, 3}, "/down": {503, 3}, "/gone": {404, 1}} {
		body, code, err := fetch(server.URL+path, time.Millisecond)
		if err != nil || code != want.code || asked[path] != want.asked || (code == 200) != (string(body) == "hello") {
			t.Errorf("%s gave %d %q, %v after %d tries", path, code, body, err, asked[path])
		}
	}
}

func TestEveryCommandIsTested(t *testing.T) {
	for _, c := range rootCmd.Commands() {
		if c.Name() == "help" || c.Name() == "completion" {
			continue // these come with Cobra
		}
		if commandTests[c.Name()] == nil {
			t.Errorf("sef %s has no test: add one to commandTests", c.Name())
		}
	}
}

// slowCommands are how many seconds the slow tests take, to split them evenly. It's
// fine for these to be off, or for a command to be missing.
var slowCommands = map[string]int{"space": 120, "setup": 45, "move": 60, "report": 25, "convert": 25, "upgrade": 25,
	"tuneup": 20, "shrink": 20, "secure": 20, "net": 15, "repair": 15, "history": 15, "open": 40}

// splitCommands hands out the commands, slowest first, to whichever part has the least.
func splitCommands(parts int) [][]string {
	seconds := func(name string) int { return cmp.Or(slowCommands[name], 5) }
	names := slices.SortedFunc(maps.Keys(commandTests), func(a, b string) int {
		return cmp.Or(seconds(b)-seconds(a), strings.Compare(a, b))
	})
	split, total := make([][]string, parts), make([]int, parts)
	for _, name := range names {
		least := slices.Index(total, slices.Min(total))
		split[least] = append(split[least], name)
		total[least] += seconds(name)
	}
	return split
}

func TestEveryPartTogetherRunsEverything(t *testing.T) {
	for parts := 1; parts <= 4; parts++ {
		all := slices.Concat(splitCommands(parts)...)
		slices.Sort(all)
		if want := slices.Sorted(maps.Keys(commandTests)); !slices.Equal(all, want) {
			t.Errorf("%d parts run %v, want %v", parts, all, want)
		}
	}
}

// TestCommands runs every command for real. It restarts the Dock, clears caches
// and so on, so it only runs on GitHub's throwaway machines.
func TestCommands(t *testing.T) {
	if os.Getenv("SEF_TEST_COMMANDS") == "" {
		t.Skip("changes the computer; set SEF_TEST_COMMANDS=1 to run it anyway")
	}
	binary := buildSef(t, "dev")
	// GitHub splits them over machines that work side by side: part 2/3 is the second of three.
	part, parts := 1, 1
	if text := os.Getenv("SEF_TEST_PART"); text != "" {
		if _, err := fmt.Sscanf(text, "%d/%d", &part, &parts); err != nil || part < 1 || part > parts {
			t.Fatalf("SEF_TEST_PART is %q, not something like 1/3", text)
		}
	}
	for _, name := range splitCommands(parts)[part-1] {
		test := commandTests[name]
		t.Run(name, func(t *testing.T) { test(t, sefRunner{binary, t.TempDir()}) })
	}
}

// sefRunner runs a built copy of sef with its own empty home folder.
type sefRunner struct{ binary, home string }

func (s sefRunner) configPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(s.home, "sef", "config.json")
	}
	return filepath.Join(s.home, ".config", "sef", "config.json")
}

func (s sefRunner) run(t *testing.T, args ...string) string {
	t.Helper()
	return s.runWith(t, "", args...)
}

// runWith also types answers to the questions sef asks.
func (s sefRunner) runWith(t *testing.T, answers string, args ...string) string {
	t.Helper()
	// A file rather than a pipe: a restarted Explorer would hold a pipe open forever.
	// Explorer keeps the file open too, so failing to delete it is fine.
	log, err := os.CreateTemp("", "sef-output-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(log.Name())
	defer log.Close()
	c := exec.Command(s.binary, args...)
	c.Stdout, c.Stderr = log, log
	c.Stdin = strings.NewReader(answers)
	c.Env = append(os.Environ(), "HOME="+s.home, "AppData="+s.home,
		"XDG_CONFIG_HOME="+filepath.Join(s.home, ".config"), "XDG_DATA_HOME="+filepath.Join(s.home, ".local", "share"), "XDG_CACHE_HOME="+filepath.Join(s.home, ".cache"))
	runErr := c.Run()
	out, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sef %s\n%s", strings.Join(args, " "), out)
	if runErr != nil {
		t.Fatalf("sef %s: %v", strings.Join(args, " "), runErr)
	}
	return string(out)
}

// asRoot sets something up on GitHub's Linux machines, where sudo asks for nothing.
func asRoot(t *testing.T, script string) {
	t.Helper()
	if out, err := exec.Command("sudo", "sh", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func readClipboard(t *testing.T) string {
	t.Helper()
	read := exec.Command("pbpaste")
	read.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	if runtime.GOOS == "windows" {
		read = exec.Command("powershell", "-NoProfile", "-Command", "[Console]::OutputEncoding = [Text.Encoding]::UTF8; Get-Clipboard")
	} else if runtime.GOOS == "linux" {
		read = exec.Command("xclip", "-selection", "clipboard", "-out")
	}
	copied, err := read.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(copied))
}

func buildSef(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sef.exe")
	build := exec.Command("go", "build", "-ldflags", "-X github.com/SEF-101/sef/cmd.version="+version, "-o", path, "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return path
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustContain(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("output is missing %q", want)
		}
	}
}

func mustNotContain(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("output should not contain %q", bad)
		}
	}
}
