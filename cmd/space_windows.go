package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const trashName = "Recycle Bin"

var (
	getCompressedFileSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")
	shFileOperation       = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")
)

func systemFolders() []string {
	var dirs []string
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if dir := os.Getenv(name); dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// personalFolders are the standard folders for a person's own files, which OneDrive
// may have moved.
func personalFolders() []string {
	var dirs []string
	for _, id := range []*windows.KNOWNFOLDERID{
		windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads,
		windows.FOLDERID_Videos, windows.FOLDERID_Music, windows.FOLDERID_Pictures,
	} {
		if dir, err := windows.KnownFolderPath(id, 0); err == nil {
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

// lastChanged is when a file was changed or arrived here, whichever is later. A
// download can keep a date from long before.
func lastChanged(info fs.FileInfo) time.Time {
	changed := info.ModTime()
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if made := time.Unix(0, data.CreationTime.Nanoseconds()); made.After(changed) {
			return made
		}
	}
	return changed
}

func moveToTrash(_ context.Context, path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list of files ends with an extra zero
	const (
		remove = 3
		// Recycle without asking, but have Windows warn first if a file is too big for
		// the Recycle Bin and would be deleted for good.
		flags = 0x0040 | 0x0010 | 0x4000
	)
	op := struct {
		window   uintptr
		action   uint32
		from, to *uint16
		flags    uint16
		aborted  int32
		names    uintptr
		title    *uint16
	}{action: remove, from: &from[0], flags: flags}
	code, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if code != 0 {
		return fmt.Errorf("Windows gave error %d", code)
	}
	if op.aborted != 0 {
		return errors.New("it was canceled")
	}
	return nil
}
