# sef

A command line tool for the convenient things I do all the time. Works on Mac, Windows and Linux.

## Install

Mac and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/SEF-101/sef/main/install.sh | sh
```

On Linux without `curl`, use `wget -qO- https://raw.githubusercontent.com/SEF-101/sef/main/install.sh | sh`. Linux support is made for Ubuntu and Debian, and systems based on them.

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/SEF-101/sef/main/install.ps1 | iex
```

## Commands

| Command | What it does |
| --- | --- |
| `sef` | Shows a menu of everything below. Use the arrow keys, or type to search. |
| `sef tuneup` | Checks the computer, offers to clear caches, old files and startup items and to fix security problems, then saves a before and after report. Asks before every change. Try `sef tuneup --client "Pat Lee"`. |
| `sef setup` | Shows a checklist of over 100 popular apps and installs everything you tick. `sef setup chrome zoom` skips the checklist, and `--list` shows the names. `--save office` saves your picks as a bundle, and `--bundle office` installs it. Uses Homebrew on Mac, winget on Windows, and Flathub and apt on Linux. |
| `sef upgrade` | Lists apps with a newer version and updates the ones you pick. `sef upgrade zoom` updates one. Uses Homebrew on Mac, winget on Windows, and Flathub and apt on Linux. |
| `sef remove` | Uninstalls the apps you pick, then lists the settings and saved data they left behind and asks before moving those to the Trash. `sef remove zoom` goes straight to one. |
| `sef search` | Finds any file or folder on the whole computer by name, as you type. `sef search budget 2026` prints the matches, `"*.pdf"` finds every PDF, and `--in ~/Documents` looks in one folder. The first time can take a few minutes, and after that it starts right away. On Windows the first time is much faster in a terminal opened as administrator. |
| `sef shrink` | Saves smaller copies of pictures, videos and PDFs, small enough to send. `sef shrink trip.mov --under 25MB` keeps going until it fits. On Windows and Linux, videos need `sef setup ffmpeg` first. HEIC photos need it too on Windows, and `sef setup heic` on Linux. |
| `sef convert` | Saves copies that open anywhere: iPhone photos (HEIC) become JPG, and videos become MP4. `--to png` or `--to pdf` makes something else, and several pictures go in one PDF. Windows and Linux need the same extras as `shrink`. |
| `sef text` | Reads the text in a picture and copies it. On a Mac, `sef text` alone lets you drag a box around part of the screen. On Windows and Linux it reads a picture you copied. Linux needs `sef setup ocr` first. |
| `sef transcribe` | Writes down what's said in a recording or video, on this computer. `--subtitles` makes subtitles, and `--best` is slower and makes fewer mistakes. The first time, it downloads a free speech model (190 MB, or 574 MB for `--best`). |
| `sef tidy` | Sorts loose files in Downloads into folders such as Pictures, Documents and Installers, after asking. `sef tidy ~/Desktop` does another folder, and `--undo` puts everything back. |
| `sef qr` | Makes a QR code for a link or text, as in `sef qr example.com`. `--wifi "Pat's House"` makes one that joins a network, and `--out code.png` saves it as a picture. |
| `sef open` | Opens a settings page or system tool by name, as in `sef open bluetooth` or `sef open task manager`. The names are the same on every system. Run it alone for the list. Linux needs GNOME or KDE for the settings pages. |
| `sef restart` | Restarts into the screen you need: `sef restart bios`, `safe` or `recovery`. When a computer only allows that with a key or button, it says which one. Asks before restarting. |
| `sef wake` | Turns on another computer on the network. `sef wake --this`, on that computer, says whether it allows that and what to type here to save it. Then it's `sef wake office`. |
| `sef awake` | Keeps the computer from going to sleep until you press Ctrl+C, for a time (`sef awake 2h`), or until a command finishes (`sef awake -- npm run build`). `--screen` keeps the screen on too. |
| `sef repair` | Lists the fixes for this computer. `sef repair dns` runs one. |
| `sef clean` | Finds caches and old `node_modules`, shows their size, and asks before deleting. |
| `sef space` | Shows what is filling the disk, biggest first, and what grew since an earlier scan. `sef space ~/Downloads` looks inside one folder. `--old` lists big files not changed in a year, `--duplicates` lists identical ones, and `--trash` lets you pick files to move to the Trash. Files inside apps and code projects are never offered by `--old` or `--duplicates`. |
| `sef startup` | Lists what opens at startup. `sef startup off spotify` turns one off, and `on` turns it back on. |
| `sef checkup` | Checks health and security, shows what needs attention, and fixes the problems you pick by number. `--all` also shows what's fine. `--save` makes a SEF-branded page to email or print, as in `sef checkup --save --client "Pat Lee" --net`. |
| `sef checkup battery` | Looks closer at one part: `battery`, `crashes` or `security`. |
| `sef live` | Shows how busy the processor, memory, disk and internet are, every second, and which apps are using them. |
| `sef watch` | Leave it running to catch slowdowns and internet drops that come and go. It notes when they happened and which app, or which part of the connection, was to blame. `--for 8h` stops by itself, and `--last` shows what it found. |
| `sef history` | Lists past checkups on this computer and what changed since the last visit. `sef history 3` shows one in full. |
| `sef secure` | Offers to fix security problems, one question at a time, then checks again. Some fixes open the settings page for you to finish. |
| `sef specs` | Shows the model, serial number, processor, memory, storage, screens and warranty page. `--copy` copies them, and `--client "Pat Lee"` saves them as a SEF-branded page. |
| `sef score` | Times the processor, memory and disk and gives one number. A 2024 MacBook Pro (M4) scores 1000. Run it before and after an upgrade to see the difference. |
| `sef move` | Run it on an old computer: lists the apps to install on the new one with one command, the folders to copy, and what people forget. `--client "Pat Lee"` saves it as a page. |
| `sef wipe` | Goes through what to do before selling or recycling a computer, then opens the system's screen for erasing. Never erases anything itself. |
| `sef net` | Checks Wi-Fi, router, internet and speed, and says where a problem is. `--quick` skips the speed test. |
| `sef brand` | Shows the SEF colors, fonts and logo. `sef brand blue` copies one. |
| `sef config` | Shows where the settings file is, creating it if needed. |
| `sef update` | Updates sef to the newest release. |
| `sef uninstall` | Removes sef, its settings and everything it saved for itself, after asking. `--keep-settings` leaves the settings. |

`repair`, `restart`, `clean`, `setup`, `upgrade`, `remove`, `tidy`, `secure`, `tuneup` and `uninstall` take `--dry-run` to show what would happen without doing it.

`text` and `transcribe` work on your computer and upload nothing. `transcribe` uses [whisper.cpp](https://github.com/ggml-org/whisper.cpp), from Homebrew on a Mac and from its own releases elsewhere, and checks every download.

`net` measures speed with Apple's speed test service. Saved pages leave out IP addresses and file names. They do list security problems, so only send one to the person it's about.

`sef report`, `sef security`, `sef battery` and `sef crashes` still work on their own.

## Settings

Settings stay on your computer, not in this repo. Run `sef config` to find the file.

```json
{
  "project_dirs": ["~/code"],
  "stale_days": 30,
  "bundles": { "office": ["chrome", "zoom", "slack"] },
  "computers": { "office": { "hardware": "3c:22:fb:01:02:03", "address": "192.168.1.20" } }
}
```

`clean` looks in `project_dirs` for `node_modules` in projects with no changes in the last `stale_days` days. `sef setup --save` writes `bundles` for you, and `sef wake --save` writes `computers`.

## Develop

Needs [Go](https://go.dev/dl/).

```sh
go run . repair
go test ./...
```

Each command is one file in `cmd/`. To add one, copy `cmd/config.go`, rename it, and change what it does. Then add a run of it to `commandTests` in `cmd/commands_test.go`; the tests fail until you do. Apps for `sef setup` are listed in `cmd/setup_apps.go`. Fixes for `sef repair` are listed per system in `cmd/repair_darwin.go`, `cmd/repair_windows.go` and `cmd/repair_linux.go`.

Every push runs all the commands for real on GitHub's Mac, Windows and Linux machines, and a release only goes out if they pass.

## Release

Push a version tag. GitHub Actions builds every version, publishes the release, and tests the installers.

```sh
git tag v0.1.0
git push origin v0.1.0
```
