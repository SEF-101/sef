package cmd

import (
	"io/fs"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getCompressedFileSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

func systemFolders() []string {
	var dirs []string
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if dir := os.Getenv(name); dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// sizeOnDisk is the space a file really takes, which is none when it is only in OneDrive.
func sizeOnDisk(path string, info fs.FileInfo) (int64, any) {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return info.Size(), nil
	}
	const online = windows.FILE_ATTRIBUTE_OFFLINE | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
	const squeezed = windows.FILE_ATTRIBUTE_COMPRESSED | windows.FILE_ATTRIBUTE_SPARSE_FILE
	switch {
	case data.FileAttributes&online != 0:
		return 0, nil
	case data.FileAttributes&squeezed == 0:
		return info.Size(), nil
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return info.Size(), nil
	}
	var high uint32
	low, _, err := getCompressedFileSize.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xFFFFFFFF && err != windows.ERROR_SUCCESS {
		return info.Size(), nil
	}
	return int64(high)<<32 | int64(uint32(low)), nil
}

// Go doesn't treat links to other drives as folders on Windows, so there is nothing to skip.
func onSameDisk(string, fs.FileInfo, fs.FileInfo) bool { return true }
