package cmd

import (
	"io/fs"
	"syscall"
)

// dataless marks files and folders whose contents are only in iCloud.
const dataless = 0x40000000

func systemFolders() []string { return []string{"/Applications", "/Library", "/opt"} }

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
