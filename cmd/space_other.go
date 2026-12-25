//go:build !darwin && !windows

package cmd

import (
	"context"
	"errors"
	"io/fs"
	"time"
)

const trashName = "Trash"

func systemFolders() []string { return nil }

func sizeOnDisk(_ string, info fs.FileInfo) (int64, any) { return info.Size(), nil }

func onSameDisk(string, fs.FileInfo, fs.FileInfo) bool { return true }

func lastChanged(info fs.FileInfo) time.Time { return info.ModTime() }

func moveToTrash(context.Context, string) error {
	return errors.New("this only works on Mac and Windows")
}

func personalFolders() []string { return nil }
