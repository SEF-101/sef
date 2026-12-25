package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const trashName = "Trash"

func systemFolders() []string { return []string{"/usr", "/opt", "/var"} }

// personalFolders are the standard folders for a person's own files. Their names depend
// on the language, so a settings file lists them.
func personalFolders() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	settings := map[string]string{}
	if dir, err := os.UserConfigDir(); err == nil {
		settings = parseSettings(readText(filepath.Join(dir, "user-dirs.dirs")))
	}
	return listedFolders(home, settings)
}

func listedFolders(home string, settings map[string]string) []string {
	var dirs []string
	for _, f := range [][2]string{{"DESKTOP", "Desktop"}, {"DOCUMENTS", "Documents"}, {"DOWNLOAD", "Downloads"},
		{"VIDEOS", "Videos"}, {"MUSIC", "Music"}, {"PICTURES", "Pictures"}} {
		dir := filepath.Join(home, f[1])
		if named := settings["XDG_"+f[0]+"_DIR"]; named != "" {
			dir = filepath.Clean(strings.Replace(named, "$HOME", home, 1))
		}
		// Pointing one at the home folder itself is how people turn it off.
		if dir != filepath.Clean(home) && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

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

// onSameDisk keeps the scan off other drives, network folders and Snap apps, which
// each look like a small drive.
func onSameDisk(_ string, info, root fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	start, okStart := root.Sys().(*syscall.Stat_t)
	return !ok || !okStart || st.Dev == start.Dev
}

func lastChanged(info fs.FileInfo) time.Time { return info.ModTime() }

// moveToTrash follows the rules that Linux desktops share, so files show up in the Trash
// there and can be put back.
func moveToTrash(ctx context.Context, path string) error {
	data := dataDir()
	if data == "" {
		return errors.New("couldn't find the Trash")
	}
	err := trashInto(filepath.Join(data, "Trash"), path, time.Now())
	if errors.Is(err, syscall.EXDEV) {
		// Other drives have a Trash of their own, which this program knows how to find.
		if text, err := exec.CommandContext(ctx, "gio", "trash", "--", path).CombinedOutput(); err != nil {
			return fmt.Errorf("couldn't move it to the Trash: %s", lastLines(string(text)+"\n"+err.Error(), 1))
		}
		return nil
	}
	return err
}

func trashInto(trash, path string, now time.Time) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for _, dir := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(trash, dir), 0o700); err != nil {
			return err
		}
	}
	note := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: path}).EscapedPath(), now.Format("2006-01-02T15:04:05"))
	base := filepath.Base(path)
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s.%d%s", strings.TrimSuffix(base, filepath.Ext(base)), n, filepath.Ext(base))
		}
		// Creating the note claims the name, so nothing already in the Trash is replaced.
		info := filepath.Join(trash, "info", name+".trashinfo")
		file, err := os.OpenFile(info, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = file.WriteString(note)
		if err = errors.Join(err, file.Close()); err == nil {
			target := filepath.Join(trash, "files", name)
			if _, taken := os.Lstat(target); taken == nil {
				os.Remove(info)
				continue
			}
			err = os.Rename(path, target)
		}
		if err != nil {
			os.Remove(info)
		}
		return err
	}
}
