//go:build windows

package desktop

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"other/go-printer-termal/assets"
)

type nativeHost struct {
	hwnd, instance, icon  uintptr
	font, boldFont, brush uintptr
	cellWidth, cellHeight int32
	taskbarCreated        uint32
	trayAdded, notified   bool
	lastConnection        string
	highSurrogate         uint16
	closing               bool
	gui                   bool
}

var hostThreads sync.Map
var windowCallback = windows.NewCallback(windowProcedure)

func Supported() bool { return true }

func ReportError(err error) {
	for _, arg := range os.Args[1:] {
		if arg == "-request-exit" || arg == "--request-exit" {
			return
		}
		if arg == "-headless" || arg == "--headless" || arg == "-show-device-id" || arg == "--show-device-id" {
			return
		}
	}
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide("GMV Print Agent gagal dijalankan.\n\n"+err.Error()))), uintptr(unsafe.Pointer(wide("GMV Print Agent"))), 0x10)
}

// Open acquires a per-user/session instance gate before any store, worker or
// network connection is created. A second launch only activates the first window.
func Open(gui bool) (*Host, bool, error) {
	name, err := instanceName()
	if err != nil {
		return nil, false, err
	}
	return openNamed(name, gui)
}

func instanceName() (string, error) {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	user, err := token.GetTokenUser()
	token.Close()
	if err != nil {
		return "", err
	}
	return "GMVPrintAgent." + user.User.Sid.String(), nil
}

func openNamed(name string, gui bool) (*Host, bool, error) {
	gate, err := windows.CreateMutex(nil, false, wide(`Local\`+name))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		defer windows.CloseHandle(gate)
		// First launch may still be registering its window class.
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			hwnd, _, _ := findWindow.Call(uintptr(unsafe.Pointer(wide(name))), 0)
			if hwnd != 0 {
				var pid uint32
				getWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
				allowSetForegroundWindow.Call(uintptr(pid))
				postMessage.Call(hwnd, wmOpen, 0, 0)
				return nil, true, nil
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil, false, errors.New("GMV Print Agent is already starting or stopping; try opening it again shortly")
	}
	if err != nil {
		return nil, false, fmt.Errorf("create instance gate: %w", err)
	}
	if gui {
		// Console-subsystem portable builds and `go run` must not retain an
		// unrelated conhost/Terminal close button that can terminate the agent.
		kernel32.NewProc("FreeConsole").Call()
	}
	h := &Host{events: make(chan Event, 64), exit: make(chan struct{}), done: make(chan struct{}), drained: make(chan struct{}), native: &nativeHost{gui: gui}}
	ready := make(chan error, 1)
	go h.messageLoop(name, gate, ready)
	if err := <-ready; err != nil {
		<-h.done
		return nil, false, err
	}
	return h, false, nil
}

func (h *Host) messageLoop(name string, gate windows.Handle, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(h.done)
	defer windows.CloseHandle(gate)
	thread := windows.GetCurrentThreadId()
	hostThreads.Store(thread, h)
	defer hostThreads.Delete(thread)
	n := h.native
	n.instance, _, _ = getModuleHandle.Call(0)
	// Use system DPI scaling; GDI metrics below are measured at the same DPI.
	user32.NewProc("SetProcessDPIAware").Call()
	var err error
	n.icon, err = applicationIcon()
	if err != nil {
		ready <- err
		return
	}
	defer destroyIcon.Call(n.icon)
	cursor, _, _ := loadCursor.Call(0, 32512)
	class := windowClass{Size: uint32(unsafeSizeWindowClass()), Procedure: windowCallback, Instance: n.instance, Icon: n.icon, SmallIcon: n.icon, Cursor: cursor, ClassName: wide(name)}
	atom, _, callErr := registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		ready <- fmt.Errorf("register desktop window: %w", callErr)
		return
	}
	defer unregisterClass.Call(uintptr(unsafe.Pointer(class.ClassName)), n.instance)
	hwnd, _, callErr := createWindow.Call(0, uintptr(unsafe.Pointer(class.ClassName)), uintptr(unsafe.Pointer(wide("GMV Print Agent"))), 0x00cf0000, 0x80000000, 0x80000000, 1280, 820, 0, 0, n.instance, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("create desktop window: %w", callErr)
		return
	}
	n.hwnd = hwnd
	defer func() {
		if !n.closing {
			destroyWindow.Call(hwnd)
		}
	}()
	if err := n.initDrawing(); err != nil {
		ready <- err
		return
	}
	defer n.closeDrawing()
	msg, _, _ := registerWindowMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	n.taskbarCreated = uint32(msg)
	if n.gui && !h.addTray() {
		ready <- errors.New("could not create the Windows notification icon")
		return
	}
	defer h.removeTray()
	h.resize()
	if n.gui {
		showWindow.Call(hwnd, 5)
	}
	ready <- nil
	var m message
	for {
		result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	h.requestExit()
}

func (h *Host) Present(frame string, status Status) {
	h.mu.Lock()
	changed := h.frame != frame || h.status != status
	h.frame, h.status = frame, status
	h.mu.Unlock()
	if changed {
		postMessage.Call(h.native.hwnd, wmPresent, 0, 0)
	}
}
func (h *Host) Hide() { postMessage.Call(h.native.hwnd, wmHide, 0, 0) }
func (h *Host) Close() {
	h.closeOnce.Do(func() { postMessage.Call(h.native.hwnd, wmDispose, 0, 0); <-h.done })
}
func (h *Host) openWindow() {
	if !h.native.gui {
		return
	}
	showWindow.Call(h.native.hwnd, 9) // SW_RESTORE also restores a minimized window.
	setForegroundWindow.Call(h.native.hwnd)
}
func (h *Host) hideWindow() {
	// Do not hide if Explorer is unavailable and the tray cannot be restored.
	if !h.native.trayAdded && !h.addTray() {
		return
	}
	showWindow.Call(h.native.hwnd, 0)
	if !h.native.notified {
		h.native.notified = true
		d := h.iconData()
		d.Flags = 0x10 // NIF_INFO
		copyWide(d.InfoTitle[:], "GMV Print Agent")
		copyWide(d.Info[:], "Aplikasi tetap berjalan di background dan siap menerima perintah cetak.")
		d.InfoFlags = 1
		notifyIcon.Call(1, uintptr(unsafe.Pointer(&d)))
	}
}
func (h *Host) iconData() notificationIcon {
	d := notificationIcon{Window: h.native.hwnd, ID: 1, Flags: 1 | 2 | 4, Callback: wmTray, Icon: h.native.icon}
	d.Size = uint32(unsafeSizeNotificationIcon())
	h.mu.Lock()
	connection := h.status.Connection()
	h.mu.Unlock()
	copyWide(d.Tip[:], "GMV Print Agent - "+connection)
	return d
}
func (h *Host) addTray() bool {
	d := h.iconData()
	ok, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(&d)))
	h.native.trayAdded = ok != 0
	if ok != 0 {
		h.native.lastConnection = windows.UTF16ToString(d.Tip[:])
		// Use legacy callback semantics deliberately: lParam is the mouse message.
	}
	return ok != 0
}
func (h *Host) removeTray() {
	if h.native.trayAdded {
		d := h.iconData()
		notifyIcon.Call(2, uintptr(unsafe.Pointer(&d)))
		h.native.trayAdded = false
	}
}
func (h *Host) updateTray() {
	if !h.native.trayAdded {
		h.addTray()
		return
	}
	d := h.iconData()
	tip := windows.UTF16ToString(d.Tip[:])
	if tip != h.native.lastConnection {
		if ok, _, _ := notifyIcon.Call(1, uintptr(unsafe.Pointer(&d))); ok != 0 {
			h.native.lastConnection = tip
		}
	}
}
func (h *Host) contextMenu() {
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)
	h.mu.Lock()
	status := h.status
	h.mu.Unlock()
	for _, item := range []struct {
		label     string
		id, flags uintptr
	}{
		{"GMV Print Agent", 0, 2}, {"MQTT: " + status.Connection(), 0, 2}, {"Printer: " + status.PrinterLabel(), 0, 2},
		{"", 0, 0x800}, {"Open Application", menuOpen, 0}, {"", 0, 0x800}, {"Exit Application", menuExit, 0},
	} {
		appendMenu.Call(menu, item.flags, item.id, uintptr(unsafe.Pointer(wide(item.label))))
	}
	var p point
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	setForegroundWindow.Call(h.native.hwnd)
	choice, _, _ := trackPopupMenu.Call(menu, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, h.native.hwnd, 0)
	postMessage.Call(h.native.hwnd, 0, 0, 0)
	switch choice {
	case menuOpen:
		h.openWindow()
	case menuExit:
		h.requestExit()
	}
}

func windowProcedure(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	value, ok := hostThreads.Load(windows.GetCurrentThreadId())
	if !ok {
		result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
		return result
	}
	h := value.(*Host)
	n := h.native
	switch msg {
	case wmClose, wmHide:
		h.hideWindow()
		return 0
	case wmOpen:
		h.openWindow()
		return 0
	case wmDispose:
		h.removeTray()
		n.closing = true
		destroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		h.requestExit()
		postQuitMessage.Call(0)
		return 0
	case wmRequestExit:
		h.requestExit()
		return 0
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		if wParam != 0 {
			h.requestExit()
			// Windows limits end-session cleanup. Workers run on other threads.
			select {
			case <-h.drained:
			case <-time.After(4 * time.Second):
			}
			h.removeTray()
		}
		return 0
	case wmTray:
		switch uint32(lParam) {
		case 0x203, 0x400, 0x401, 0x405:
			h.openWindow() // double-click, keyboard activation or notification click
		case 0x205, wmContextMenu:
			h.contextMenu()
		}
		return 0
	case wmPresent:
		h.updateTray()
		invalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmSize:
		if n.cellWidth > 0 && wParam != 1 {
			h.resize()
		}
		return 0
	case wmPaint:
		h.paint(hwnd)
		return 0
	case wmEraseBackground:
		return 1
	case wmKeyDown:
		if h.keyDown(uint32(wParam)) {
			return 0
		}
	case wmChar:
		h.character(uint16(wParam))
		return 0
	case wmSysKeyDown:
		// Alt+F4 is handled by DefWindowProc -> WM_CLOSE -> hide.
	default:
		if n.gui && n.taskbarCreated != 0 && msg == n.taskbarCreated {
			n.trayAdded = false
			if !h.addTray() {
				h.openWindow()
			}
			return 0
		}
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return result
}

func applicationIcon() (uintptr, error) {
	data := assets.Icon
	if len(data) < 6 {
		return 0, errors.New("application icon is missing")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	best := -1
	for i := 0; i < count; i++ {
		offset := 6 + i*16
		if offset+16 > len(data) {
			return 0, errors.New("invalid application icon")
		}
		if best < 0 || data[offset] == 32 {
			best = offset
		}
		if data[offset] == 32 {
			break
		}
	}
	if best < 0 {
		return 0, errors.New("application icon has no images")
	}
	size := int(binary.LittleEndian.Uint32(data[best+8 : best+12]))
	start := int(binary.LittleEndian.Uint32(data[best+12 : best+16]))
	if start < 0 || size <= 0 || start > len(data)-size {
		return 0, errors.New("invalid application icon image")
	}
	icon, _, err := createIcon.Call(uintptr(unsafe.Pointer(&data[start])), uintptr(size), 1, 0x30000, 32, 32, 0)
	runtime.KeepAlive(data)
	if icon == 0 {
		return 0, fmt.Errorf("load application icon: %w", err)
	}
	return icon, nil
}

func (h *Host) keyDown(key uint32) bool {
	shift, _, _ := getKeyState.Call(0x10)
	ctrl, _, _ := getKeyState.Call(0x11)
	if ctrl&0x8000 != 0 && key >= 'A' && key <= 'Z' {
		h.send(Event{Key: "ctrl+" + string(rune(key+'a'-'A'))})
		return true
	}
	keys := map[uint32]string{0x08: "backspace", 0x09: "tab", 0x0d: "enter", 0x1b: "esc", 0x21: "pgup", 0x22: "pgdown", 0x23: "end", 0x24: "home", 0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down", 0x2e: "delete"}
	if name, ok := keys[key]; ok {
		if name == "tab" && shift&0x8000 != 0 {
			name = "shift+tab"
		}
		h.send(Event{Key: name})
		return true
	}
	return false
}
func (h *Host) character(ch uint16) {
	// WM_CHAR is also generated for keys already handled by WM_KEYDOWN.
	if ch < 32 || ch == 127 {
		return
	}
	if ch >= 0xd800 && ch <= 0xdbff {
		h.native.highSurrogate = ch
		return
	}
	r := rune(ch)
	if ch >= 0xdc00 && ch <= 0xdfff {
		r = utf16.DecodeRune(rune(h.native.highSurrogate), r)
	}
	h.native.highSurrogate = 0
	h.send(Event{Text: string(r)})
}
