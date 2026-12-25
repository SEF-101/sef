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
| `sef shrink` | Saves smaller copies of pictures, videos and PDFs, small enough to send. `sef shrink trip.mov --under 25MB` keeps going until it fits. On Windows and Linux, videos need `sef setup ffmpeg` first. HEIC photos need it too on Windows, and `sef setup heic` on Linux. |
| `sef convert` | Saves copies that open anywhere: iPhone photos (HEIC) become JPG, and videos become MP4. `--to png` or `--to pdf` makes something else, and several pictures go in one PDF. Windows and Linux need the same extras as `shrink`. |
| `sef repair` | Lists the fixes for this computer. `sef repair dns` runs one. |
| `sef clean` | Finds caches and old `node_modules`, shows their size, and asks before deleting. |
| `sef space` | Shows what is filling the disk, biggest first, and what grew since an earlier scan. `sef space ~/Downloads` looks inside one folder. `--old` lists big files not changed in a year, `--duplicates` lists identical ones, and `--trash` lets you pick files to move to the Trash. Files inside apps and code projects are never offered by `--old` or `--duplicates`. |
| `sef startup` | Lists what opens at startup. `sef startup off spotify` turns one off, and `on` turns it back on. |
| `sef checkup` | Checks disk, personal files, startup items, security, memory, battery, crashes, updates, and what is using the most. Changes nothing. |
| `sef history` | Lists past checkups on this computer and what changed since the last visit. `sef history 3` shows one in full. |
| `sef crashes` | Shows which apps crashed or froze lately and how often. |
| `sef battery` | Shows the battery's health, what is using it up, and on a Mac what keeps it awake. |
| `sef security` | Checks disk encryption, the firewall, updates, screen lock, remote access and more, and says how to fix each problem. Changes nothing, and doesn't scan for viruses. |
| `sef secure` | Offers to fix what `security` finds, one question at a time, then checks again. Some fixes open the settings page for you to finish. |
| `sef specs` | Shows the model, serial number, processor, memory, storage, screens and warranty page. `--copy` copies them, and `--client "Pat Lee"` saves them as a SEF-branded page. |
| `sef move` | Run it on an old computer: lists the apps to install on the new one with one command, the folders to copy, and what people forget. `--client "Pat Lee"` saves it as a page. |
| `sef wipe` | Goes through what to do before selling or recycling a computer, then opens the system's screen for erasing. Never erases anything itself. |
| `sef net` | Checks Wi-Fi, router, internet and speed, and says where a problem is. `--quick` skips the speed test. |
| `sef report` | Saves a checkup and security check as a SEF-branded page to email or print, with what changed since an earlier checkup. Try `sef report --client "Pat Lee" --net`. |
| `sef brand` | Shows the SEF colors, fonts and logo. `sef brand blue` copies one. |
| `sef config` | Shows where the settings file is, creating it if needed. |
| `sef update` | Updates sef to the newest release. |
| `sef uninstall` | Removes sef, its settings, saved scan and saved checkups, after asking. `--keep-settings` leaves the settings. |

`repair`, `clean`, `setup`, `upgrade`, `secure`, `tuneup` and `uninstall` take `--dry-run` to show what would happen without doing it.

`net` measures speed with Apple's speed test service. Reports leave out IP addresses and file names. They do list security problems, so only send one to the person it's about.

## Settings

Settings stay on your computer, not in this repo. Run `sef config` to find the file.

```json
{
  "project_dirs": ["~/code"],
  "stale_days": 30,
  "bundles": { "office": ["chrome", "zoom", "slack"] }
}
```

`clean` looks in `project_dirs` for `node_modules` in projects with no changes in the last `stale_days` days. `sef setup --save` writes `bundles` for you.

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
