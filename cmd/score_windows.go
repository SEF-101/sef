package cmd

import (
	"os"

	"golang.org/x/sys/windows"
)

func skipCache(*os.File) {}
func dropCache(*os.File) {}

func openUncached(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const noBuffering = 0x20000000
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, noBuffering, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
