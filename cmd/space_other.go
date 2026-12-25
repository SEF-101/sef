//go:build !darwin && !windows

package cmd

import "io/fs"

func systemFolders() []string { return nil }

func sizeOnDisk(_ string, info fs.FileInfo) (int64, any) { return info.Size(), nil }

func onSameDisk(string, fs.FileInfo, fs.FileInfo) bool { return true }
