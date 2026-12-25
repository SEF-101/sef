package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	fileManager = "its folder"
	searchNote  = "."
)

func searchDrives() (roots []string, skip map[string]bool) {
	return parseMounts(readText("/proc/self/mountinfo"))
}

// parseMounts picks real drives, and leaves out network ones, Snap apps and containers.
func parseMounts(text string) (roots []string, skip map[string]bool) {
	roots, skip = []string{"/"}, map[string]bool{}
	real := []string{"ext2", "ext3", "ext4", "xfs", "btrfs", "zfs", "f2fs", "vfat", "exfat", "ntfs", "ntfs3", "fuseblk"}
	seen := map[string]bool{}
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`)
	type mount struct{ id, path, kind string }
	var mounts []mount
	for _, line := range strings.Split(text, "\n") {
		before, after, ok := strings.Cut(line, " - ")
		f, kind := strings.Fields(before), strings.Fields(after)
		if !ok || len(f) < 5 || len(kind) == 0 {
			continue
		}
		// The same part of the same drive can show up in several places.
		m := mount{f[2] + " " + f[3], unescape.Replace(f[4]), kind[0]}
		if m.path == "/" {
			seen[m.id] = true
			continue
		}
		mounts = append(mounts, m)
	}
	for _, m := range mounts {
		skip[m.path] = true
		_, part, _ := strings.Cut(m.id, " ")
		whole := part == "/" || m.kind == "btrfs" || m.kind == "zfs"
		if slices.Contains(real, m.kind) && whole && !seen[m.id] {
			seen[m.id] = true
			roots = append(roots, m.path)
		}
	}
	return roots, skip
}

func onlyOnline(*os.File) bool { return false }

func showInFolder(path string) error { return exec.Command("xdg-open", filepath.Dir(path)).Run() }
