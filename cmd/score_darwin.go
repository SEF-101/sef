package cmd

import (
	"os"

	"golang.org/x/sys/unix"
)

// skipCache keeps the file out of memory, so reading it back tests the disk.
func skipCache(file *os.File) { unix.FcntlInt(file.Fd(), unix.F_NOCACHE, 1) }

func dropCache(*os.File) {}

func openUncached(path string) (*os.File, error) {
	file, err := os.Open(path)
	if err == nil {
		skipCache(file)
	}
	return file, err
}
