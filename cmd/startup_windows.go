package cmd

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	startupSettings = "Settings > Apps > Startup"
	startupNote     = ""

	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	run32Key    = `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`
	storeKey    = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData`
)

func startupItems(context.Context) ([]startupItem, error) {
	var items []startupItem
	var errs []error
	add := func(found []startupItem, err error) {
		items = append(items, found...)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	add(runItems(registry.CURRENT_USER, runKey, "Run"))
	add(runItems(registry.LOCAL_MACHINE, runKey, "Run"))
	add(runItems(registry.LOCAL_MACHINE, run32Key, "Run32"))
	const folder = `Microsoft\Windows\Start Menu\Programs\Startup`
	add(folderItems(registry.CURRENT_USER, filepath.Join(os.Getenv("AppData"), folder)))
	add(folderItems(registry.LOCAL_MACHINE, filepath.Join(os.Getenv("ProgramData"), folder)))
	add(storeItems())
	return items, errors.Join(errs...)
}

// startupApp is only needed on a Mac: Windows remembers items that are off.
func startupApp(string) (startupItem, bool) { return startupItem{}, false }

// runItems are the programs that installers list in the registry.
func runItems(root registry.Key, path, approved string) ([]startupItem, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	names, err := key.ReadValueNames(0)
	if err != nil {
		return nil, err
	}
	var items []startupItem
	for _, name := range names {
		command, _, err := key.GetStringValue(name)
		if err != nil || name == "" || command == "" {
			continue
		}
		items = append(items, approvedItem(root, approved, name, name, command))
	}
	return items, nil
}

// folderItems are the shortcuts in a Startup folder.
func folderItems(root registry.Key, dir string) ([]startupItem, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var items []startupItem
	for _, entry := range entries {
		if entry.IsDir() || strings.EqualFold(entry.Name(), "desktop.ini") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		items = append(items, approvedItem(root, "StartupFolder", entry.Name(), name, filepath.Join(dir, entry.Name())))
	}
	return items, nil
}

// approvedItem is switched the way Task Manager does it: a separate registry value
// says whether the item may start, and the item itself is left alone.
func approvedItem(root registry.Key, list, value, name, detail string) startupItem {
	who := "user"
	if root == registry.LOCAL_MACHINE {
		who = "everyone"
	}
	item := startupItem{name: name, id: who + "/" + list + "/" + value, detail: detail, on: true}
	if key, err := registry.OpenKey(root, approvedKey+list, registry.QUERY_VALUE); err == nil {
		defer key.Close()
		if data, _, err := key.GetBinaryValue(value); err == nil && len(data) > 0 {
			item.on = data[0]&1 == 0 // odd means off
		}
	}
	item.set = func(_ context.Context, on bool) error {
		key, _, err := registry.CreateKey(root, approvedKey+list, registry.SET_VALUE)
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%s is set up for everyone on this computer. To change it, open PowerShell as administrator and try again", name)
		}
		if err != nil {
			return err
		}
		defer key.Close()
		return key.SetBinaryValue(value, approval(on, time.Now()))
	}
	return item
}

// approval is what Task Manager writes: on or off, then when it was turned off.
func approval(on bool, now time.Time) []byte {
	data := make([]byte, 12)
	data[0] = 2
	if !on {
		data[0] = 3
		when := windows.NsecToFiletime(now.UnixNano())
		binary.LittleEndian.PutUint32(data[4:], when.LowDateTime)
		binary.LittleEndian.PutUint32(data[8:], when.HighDateTime)
	}
	return data
}

// storeItems are apps from the Microsoft Store, which keep their own switch.
func storeItems() ([]startupItem, error) {
	packages, err := subKeys(storeKey)
	if err != nil {
		return nil, err
	}
	var items []startupItem
	for _, pkg := range packages {
		tasks, err := subKeys(storeKey + `\` + pkg)
		if err != nil {
			continue // some system packages can't be read
		}
		for _, task := range tasks {
			path := storeKey + `\` + pkg + `\` + task
			key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			state, _, err := key.GetIntegerValue("State")
			key.Close()
			if err != nil {
				continue // not a startup task
			}
			items = append(items, startupItem{
				name:   storeName(pkg),
				id:     "store/" + pkg + "/" + task,
				detail: "from the Microsoft Store",
				on:     state == 2 || state == 4, // 4 is on by a company's policy
				set: func(_ context.Context, on bool) error {
					key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
					if err != nil {
						return err
					}
					defer key.Close()
					if on {
						return key.SetDWordValue("State", 2)
					}
					return key.SetDWordValue("State", 1)
				},
			})
		}
	}
	return items, nil
}

func subKeys(path string) ([]string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	return key.ReadSubKeyNames(0)
}

// storeName turns SpotifyAB.SpotifyMusic_zpdnekdrzrea0 into SpotifyMusic.
func storeName(pkg string) string {
	name, _, _ := strings.Cut(pkg, "_")
	return name[strings.LastIndex(name, ".")+1:]
}
