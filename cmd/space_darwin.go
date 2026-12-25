package cmd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const trashName = "Trash"

// dataless marks files and folders whose contents are only in iCloud.
const dataless = 0x40000000

func systemFolders() []string { return []string{"/Applications", "/Library", "/opt"} }

// personalFolders are the standard folders for a person's own files.
func personalFolders() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var dirs []string
	for _, name := range []string{"Desktop", "Documents", "Downloads", "Movies", "Music", "Pictures"} {
		dirs = append(dirs, filepath.Join(home, name))
	}
	return dirs
}

// sizeOnDisk is the space a file really takes. Files with several names also get
// an identity, so they can be counted once.
func sizeOnDisk(_ string, info fs.FileInfo) (int64, any) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), nil
	}
	var link any
	if st.Nlink > 1 {
		link = [2]uint64{uint64(st.Dev), st.Ino}
	}
	return st.Blocks * 512, link
}

// onSameDisk keeps the scan off other drives and network folders. It also skips
// folders that are only in iCloud, since listing those would download them.
func onSameDisk(path string, info, root fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	start, okStart := root.Sys().(*syscall.Stat_t)
	if !ok || !okStart {
		return true
	}
	// A Mac's disk is two volumes that look like one. /System/Volumes shows the second again.
	if st.Flags&dataless != 0 || path == "/System/Volumes" {
		return false
	}
	var data syscall.Stat_t
	return st.Dev == start.Dev || syscall.Stat("/Users", &data) == nil && st.Dev == data.Dev
}

// lastChanged is when a file was changed or arrived here, whichever is later. A
// download can keep a date from long before.
func lastChanged(info fs.FileInfo) time.Time {
	changed := info.ModTime()
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if made := time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec); made.After(changed) {
			return made
		}
	}
	return changed
}

func moveToTrash(ctx context.Context, path string) error {
	text, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", `
		ObjC.import('Foundation')
		function run(argv) {
			const error = Ref(), url = $.NSURL.fileURLWithPath(argv[0])
			const moved = $.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError(url, null, error)
			return moved ? 'moved' : ObjC.unwrap(error[0].localizedDescription)
		}`, path).Output()
	if err != nil {
		return err
	}
	if answer := strings.TrimSpace(string(text)); answer != "moved" {
		return errors.New(answer)
	}
	return nil
}
