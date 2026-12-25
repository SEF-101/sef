package cmd

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// quickNote tells people without administrator rights how to get the fast way.
func quickNote() string {
	if windows.GetCurrentProcessToken().IsElevated() {
		return ""
	}
	return ". It's much faster in a terminal opened as administrator"
}

// addDrive reads the table where Windows keeps the name of every file, instead of opening
// each folder. That takes administrator rights and an NTFS drive. Without them it adds
// nothing and says false. A file with several names is in the table once.
func addDrive(ctx context.Context, l *fileList, root string, seen *atomic.Int64) bool {
	if len(root) != 3 || root[1:] != `:\` {
		return false
	}
	table, err := readFileTable(ctx, root[:2], seen)
	if err != nil {
		return false
	}
	table.addTo(l, root)
	return true
}

// tableEntry is one file. The numbers are its place in the table and its folder's.
type tableEntry struct {
	number, parent uint64
	name           string
	folder         bool
}

type fileTable []tableEntry

func readFileTable(ctx context.Context, drive string, seen *atomic.Int64) (fileTable, error) {
	path, err := windows.UTF16PtrFromString(`\\.\` + drive)
	if err != nil {
		return nil, err
	}
	volume, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(volume)
	const enumerate = 0x900b3 // FSCTL_ENUM_USN_DATA
	from := make([]byte, 24)  // where to go on, then the range of changes: all of them
	binary.LittleEndian.PutUint64(from[16:], math.MaxInt64)
	page := make([]byte, 1<<20)
	var table fileTable
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var got uint32
		err := windows.DeviceIoControl(volume, enumerate, &from[0], uint32(len(from)), &page[0], uint32(len(page)), &got, nil)
		if errors.Is(err, windows.ERROR_HANDLE_EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if got <= 8 {
			break
		}
		copy(from, page[:8])
		if table, err = parseTablePage(table, page[8:got]); err != nil {
			return nil, err
		}
		seen.Store(int64(len(table)))
	}
	if len(table) == 0 {
		return nil, errors.New("the table is empty")
	}
	return table, nil
}

// parseTablePage reads USN_RECORD_V2 entries.
func parseTablePage(table fileTable, page []byte) (fileTable, error) {
	const place = 1<<48 - 1 // the rest counts how often the place was reused
	for len(page) > 0 {
		if len(page) < 60 {
			return nil, errors.New("the table ends early")
		}
		size := int(binary.LittleEndian.Uint32(page))
		length, at := int(binary.LittleEndian.Uint16(page[56:])), int(binary.LittleEndian.Uint16(page[58:]))
		if binary.LittleEndian.Uint16(page[4:]) != 2 || size < 60 || size > len(page) || at+length > size || at%2 != 0 {
			return nil, errors.New("the table has something unknown in it")
		}
		name := ""
		if length > 0 {
			name = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&page[at])), length/2))
		}
		table = append(table, tableEntry{
			number: binary.LittleEndian.Uint64(page[8:]) & place,
			parent: binary.LittleEndian.Uint64(page[16:]) & place,
			name:   name,
			folder: binary.LittleEndian.Uint32(page[52:])&windows.FILE_ATTRIBUTE_DIRECTORY != 0,
		})
		page = page[size:]
	}
	return table, nil
}

// addTo puts folders before what's in them, which the table doesn't. Anything that doesn't
// lead back to the drive itself is Windows' own and left out.
func (table fileTable) addTo(l *fileList, root string) {
	const top = 5 // the drive itself is always at this place
	inside := map[uint64][]int32{}
	for i, e := range table {
		if e.number != top {
			inside[e.parent] = append(inside[e.parent], int32(i))
		}
	}
	type folder struct {
		number uint64
		id     uint32
	}
	waiting := []folder{{top, l.add(root, uint32(len(l.parents)), isDir)}}
	for len(waiting) > 0 {
		f := waiting[len(waiting)-1]
		waiting = waiting[:len(waiting)-1]
		for _, i := range inside[f.number] {
			e := table[i]
			flags := byte(0)
			if e.folder {
				flags = isDir
			}
			id := l.add(e.name, f.id, flags)
			if e.folder {
				waiting = append(waiting, folder{e.number, id})
			}
		}
		delete(inside, f.number) // so a damaged table can't go in circles
	}
}
