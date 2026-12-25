package cmd

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// commandTests has one real run for every command. TestEveryCommandIsTested
// fails when a new command is missing here.
var commandTests = map[string]func(*testing.T, sefRunner){
	"brand": func(t *testing.T, sef sefRunner) {
		mustContain(t, sef.run(t, "brand"), "#5F98E7", "Anton")
		mustContain(t, sef.run(t, "brand", "blue"), "#5F98E7")
		read := exec.Command("pbpaste")
		if runtime.GOOS == "windows" {
			read = exec.Command("powershell", "-NoProfile", "-Command", "Get-Clipboard")
		}
		copied, err := read.Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(copied)); got != "#5F98E7" {
			t.Errorf("clipboard has %q", got)
		}
		logo := filepath.Join(t.TempDir(), "logo.svg")
		sef.run(t, "brand", "logo", "--out", logo)
		if saved, err := os.ReadFile(logo); err != nil || string(saved) != wordmarkSVG {
			t.Errorf("saved logo is wrong: %v", err)
		}
	},
	"checkup": func(t *testing.T, sef sefRunner) {
		out := sef.run(t, "checkup")
		mustContain(t, out, "Computer", "Last restart", "Disk", "Startup", "Security", "Memory", "Busiest apps", "Updates")
		mustNotContain(t, out, "Couldn't check", "Took too long", "powershell is working")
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
	"net": func(t *testing.T, sef sefRunner) {
		out := sef.run(t, "net")
		mustContain(t, out, "Mbps down", "The connection works")
	},
	"repair": func(t *testing.T, sef sefRunner) {
		for _, f := range fixes {
			t.Run(f.name, func(t *testing.T) {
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
		out := sef.run(t, "security")
		mustContain(t, out, "System", "Disk encryption", "Firewall", "Auto updates", "Screen lock", "Remote access", "Updates")
		mustNotContain(t, out, "Couldn't check", "Took too long")
	},
	"secure": func(t *testing.T, sef sefRunner) {
		// GitHub's machines come with plenty turned off.
		problems := []string{"! Firewall", "! Auto updates"}
		if runtime.GOOS == "windows" {
			problems = []string{"! Sign-in", "Change prompts  Programs can", "Remote Desktop"}
		}
		mustContain(t, sef.run(t, "secure", "--dry-run"), "nothing was changed")
		mustContain(t, sef.runWith(t, "", "secure"), "Nothing about security was changed")
		before := sef.run(t, "security")
		mustContain(t, before, problems...)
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
		}
		mustContain(t, sef.run(t, "setup", "chrome", app, "--dry-run"), "Dry run")
		mustContain(t, sef.run(t, "setup", app, "--yes"), "Installed 1 of 1", "sef setup "+app)
		mustContain(t, sef.run(t, "setup", app, "--yes"), "already installed", "Nothing to install")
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

		installed.run(t, "uninstall", "--dry-run")
		for _, path := range []string{program, sef.configPath()} {
			if _, err := os.Stat(path); err != nil {
				t.Fatal("a dry run removed something: ", err)
			}
		}
		mustContain(t, installed.run(t, "uninstall", "--yes"), "sef is uninstalled")
		for _, path := range []string{program, sef.configPath(), scan, filepath.Dir(scan)} {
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
			kind := "cask"
			if app.command != "" {
				kind = "formula"
			}
			answer, err := http.Get("https://formulae.brew.sh/api/" + kind + "/" + url.PathEscape(app.brew) + ".json")
			if err != nil {
				t.Error(err)
				return
			}
			defer answer.Body.Close()
			var about struct{ Deprecated, Disabled bool }
			if err := json.NewDecoder(answer.Body).Decode(&about); answer.StatusCode != http.StatusOK || err != nil || about.Disabled {
				t.Errorf("Homebrew doesn't have %s: %s, %v", app.brew, answer.Status, err)
			} else if about.Deprecated {
				t.Logf("Homebrew will drop %s soon", app.brew)
			}
		})
	}
	wait.Wait()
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

// TestCommands runs every command for real. It restarts the Dock, clears caches
// and so on, so it only runs on GitHub's throwaway machines.
func TestCommands(t *testing.T) {
	if os.Getenv("SEF_TEST_COMMANDS") == "" {
		t.Skip("changes the computer; set SEF_TEST_COMMANDS=1 to run it anyway")
	}
	binary := buildSef(t, "dev")
	for name, test := range commandTests {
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
	c.Env = append(os.Environ(), "HOME="+s.home, "AppData="+s.home)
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
