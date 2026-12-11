//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
)

// RequestExit is the installer's shutdown IPC. It never opens state or starts
// workers and waits for the existing process to release all resources.
func RequestExit(timeout time.Duration) error {
	name, err := instanceName()
	if err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		hwnd, _, _ := findWindow.Call(uintptr(unsafe.Pointer(wide(name))), 0)
		if hwnd == 0 {
			gate, err := windows.OpenMutex(windows.SYNCHRONIZE, false, wide(`Local\`+name))
			if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("query existing agent: %w", err)
			}
			windows.CloseHandle(gate)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		var pid uint32
		getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 {
			continue
		}
		process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("wait for existing agent: %w", err)
		}
		defer windows.CloseHandle(process)
		if ok, _, _ := postMessage.Call(hwnd, wmRequestExit, 0, 0); ok == 0 {
			return errors.New("could not request agent shutdown")
		}
		remaining := max(1, time.Until(deadline).Milliseconds())
		result, err := windows.WaitForSingleObject(process, uint32(remaining))
		if err != nil {
			return err
		}
		if result == windows.WAIT_OBJECT_0 {
			return nil
		}
		return errors.New("agent did not finish graceful shutdown in time; close it from the tray and retry")
	}
	return errors.New("agent is still starting or stopping; retry uninstall shortly")
}
