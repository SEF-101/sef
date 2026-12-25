package cmd

import (
	"os"

	"golang.org/x/sys/unix"
)

func skipCache(*os.File) {}

// dropCache makes Linux forget a saved file, so reading it back tests the disk.
func dropCache(file *os.File) { unix.Fadvise(int(file.Fd()), 0, 0, unix.FADV_DONTNEED) }

func openUncached(path string) (*os.File, error) {
	// Not every kind of disk can skip the cache.
	if file, err := os.OpenFile(path, os.O_RDONLY|unix.O_DIRECT, 0); err == nil {
		if _, err := file.ReadAt(alignedBlock(scorePiece), 0); err == nil {
			return file, nil
		}
		file.Close()
	}
	file, err := os.Open(path)
	if err == nil {
		unix.Fadvise(int(file.Fd()), 0, 0, unix.FADV_RANDOM)
	}
	return file, err
}
