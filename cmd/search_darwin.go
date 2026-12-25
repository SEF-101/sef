package cmd

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	fileManager = "Finder"
	searchNote  = ", and so are folders\nthat are only in iCloud. Your terminal may ask for permission to look in some folders."
)

// searchDrives is where to look: the Mac's disk, and other drives that are plugged in.
func searchDrives() (roots []string, skip map[string]bool) {
	roots, skip = []string{"/"}, map[string]bool{"/System/Volumes": true}
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return roots, skip
	}
	drives := make([]unix.Statfs_t, count)
	if count, err = unix.Getfsstat(drives, unix.MNT_NOWAIT); err != nil {
		return roots, skip
	}
	for _, d := range drives[:min(count, len(drives))] {
		path := unix.ByteSliceToString(d.Mntonname[:])
		if path == "/" {
			continue
		}
		skip[path] = true
		// Network drives can be slow or huge, and hidden ones belong to the system.
		if strings.HasPrefix(path, "/Volumes/") && d.Flags&unix.MNT_LOCAL != 0 && d.Flags&unix.MNT_DONTBROWSE == 0 && !isBackupDrive(path) {
			roots = append(roots, path)
		}
	}
	return roots, skip
}

// isBackupDrive spots Time Machine, which has everything many times over.
func isBackupDrive(path string) bool {
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		if e.Name() == "Backups.backupdb" || regexp.MustCompile(`^\d{4}-\d\d-\d\d-\d{6}\.(previous|backup|inprogress)$`).MatchString(e.Name()) {
			return true
		}
	}
	return false
}

// onlyOnline is a folder in iCloud that isn't here. Listing it would download it.
func onlyOnline(folder *os.File) bool {
	var info syscall.Stat_t
	return syscall.Fstat(int(folder.Fd()), &info) == nil && info.Flags&dataless != 0
}

func showInFolder(path string) error { return exec.Command("open", "-R", path).Run() }
