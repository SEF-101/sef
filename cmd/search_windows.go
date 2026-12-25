package cmd

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	fileManager = "File Explorer"
	searchNote  = ".\nIt lists them much faster in a terminal opened as administrator."
)

// searchDrives is every drive in or plugged into the computer, but not network ones.
func searchDrives() (roots []string, skip map[string]bool) {
	drives, _ := windows.GetLogicalDrives()
	for i := range 26 {
		if drives&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		name, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		if kind := windows.GetDriveType(name); kind == windows.DRIVE_FIXED || kind == windows.DRIVE_REMOVABLE {
			if _, err := os.Stat(root); err == nil { // a card reader can be empty
				roots = append(roots, root)
			}
		}
	}
	return roots, map[string]bool{}
}

func onlyOnline(*os.File) bool { return false }

func showInFolder(path string) error {
	c := exec.Command("explorer.exe")
	// Explorer has its own way of reading quotes. Names can't have any in them.
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return c.Start() // it says it failed even when it worked
}
