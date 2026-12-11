//go:build windows

package desktop

import (
	"os"
	"testing"
	"time"
	"unsafe"
)

// Opt-in: creates a real window and notification icon on an interactive desktop.
// Run with GMV_TRAY_INTEGRATION=1 while the installed agent is stopped.
func TestWindowsTrayWindowAndSingleInstance(t *testing.T) {
	if os.Getenv("GMV_TRAY_INTEGRATION") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	h, existing, err := Open(true)
	if err != nil {
		t.Fatal(err)
	}
	if existing {
		t.Skip("another GMV Print Agent is running")
	}
	defer h.Close()
	visible := user32.NewProc("IsWindowVisible")
	waitVisible := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			value, _, _ := visible.Call(h.native.hwnd)
			if (value != 0) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("window visibility did not become %t", want)
	}
	waitVisible(true)
	h.Present("GMV PRINT AGENT\nBackground lifecycle test", Status{MQTT: "connected", Printer: "ready"})
	postMessage.Call(h.native.hwnd, wmClose, 0, 0)
	waitVisible(false)
	select {
	case <-h.ExitRequested():
		t.Fatal("X requested service shutdown")
	default:
	}
	// Opening the executable again uses this same gate before worker creation.
	other, activated, err := Open(true)
	if err != nil || !activated || other != nil {
		t.Fatalf("duplicate instance was admitted: %v", err)
	}
	waitVisible(true)
	h.Hide()
	waitVisible(false)
	postMessage.Call(h.native.hwnd, wmTray, 1, 0x203)
	waitVisible(true)
	// Confirm a real shell notification icon exists, then verify cleanup.
	type iconID struct {
		Size   uint32
		Window uintptr
		ID     uint32
		GUID   [16]byte
	}
	id := iconID{Window: h.native.hwnd, ID: 1}
	id.Size = uint32(unsafe.Sizeof(id))
	var bounds rect
	query := shell32.NewProc("Shell_NotifyIconGetRect")
	if result, _, _ := query.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&bounds))); int32(result) < 0 {
		t.Fatal("notification icon is absent")
	}
	h.requestExit()
	select {
	case <-h.ExitRequested():
	case <-time.After(time.Second):
		t.Fatal("Exit did not request shutdown")
	}
	h.ServicesStopped()
	h.Close()
	if result, _, _ := query.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&bounds))); int32(result) >= 0 {
		t.Fatal("notification icon leaked after shutdown")
	}
}
