package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// installedProgram is where install.ps1 puts sef.
func installedProgram() (string, error) {
	local := os.Getenv("LocalAppData")
	if local == "" {
		return "", errors.New("LOCALAPPDATA is not set")
	}
	return filepath.Join(local, "Programs", "sef", "sef.exe"), nil
}

func hasPathEntry(dir string) (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()
	path, _, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	_, found := withoutPathEntry(path, dir)
	return found, err
}

func removePathEntry(dir string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	path, kind, err := key.GetStringValue("Path")
	if err != nil {
		return err
	}
	path, _ = withoutPathEntry(path, dir)
	// Keep the type, or entries like %USERPROFILE% stop working.
	if kind == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("Path", path)
	} else {
		err = key.SetStringValue("Path", path)
	}
	if err != nil {
		return err
	}
	// Tell open programs that the environment changed. It's fine if none listen.
	const everyWindow, settingChange, skipIfHung = 0xffff, 0x001a, 0x0002
	name, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		everyWindow, settingChange, 0, uintptr(unsafe.Pointer(name)), skipIfHung, 1000, 0)
	return nil
}

// removeProgram moves sef out of the way, since Windows can't delete a running
// program, and has it deleted a moment after sef exits.
func removeProgram(path string) error {
	trash := filepath.Join(os.TempDir(), fmt.Sprintf("sef-uninstalled-%d.exe", os.Getpid()))
	if err := os.Rename(path, trash); err != nil {
		return err
	}
	os.Remove(filepath.Dir(path)) // only works when it is empty
	cleanup := exec.Command("cmd")
	cleanup.Env = append(os.Environ(), "SEF_TRASH="+trash)
	cleanup.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:    `cmd /d /c ping -n 3 127.0.0.1 >nul & del "%SEF_TRASH%"`,
		HideWindow: true,
	}
	return cleanup.Start()
}

func leftoverNote() string { return "" }
