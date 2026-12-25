package cmd

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

var setThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// keepAwake asks Windows, which remembers it for as long as the thread that asked lives.
func keepAwake(screen bool) (release func(), err error) {
	const system, display, continuous = 0x1, 0x2, 0x80000000
	state := uintptr(system | continuous)
	if screen {
		state |= display
	}
	answer, stop, done := make(chan error), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if before, _, err := setThreadExecutionState.Call(state); before == 0 {
			answer <- fmt.Errorf("Windows didn't allow it: %w", err)
			return
		}
		answer <- nil
		<-stop
		setThreadExecutionState.Call(continuous)
	}()
	if err := <-answer; err != nil {
		return nil, err
	}
	return func() { close(stop); <-done }, nil
}
