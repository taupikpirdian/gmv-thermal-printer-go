//go:build windows

package desktop

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	gdi32                    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	shell32                  = windows.NewLazySystemDLL("shell32.dll")
	registerClass            = user32.NewProc("RegisterClassExW")
	createWindow             = user32.NewProc("CreateWindowExW")
	defWindowProc            = user32.NewProc("DefWindowProcW")
	getMessage               = user32.NewProc("GetMessageW")
	translateMessage         = user32.NewProc("TranslateMessage")
	dispatchMessage          = user32.NewProc("DispatchMessageW")
	postMessage              = user32.NewProc("PostMessageW")
	postQuitMessage          = user32.NewProc("PostQuitMessage")
	destroyWindow            = user32.NewProc("DestroyWindow")
	unregisterClass          = user32.NewProc("UnregisterClassW")
	showWindow               = user32.NewProc("ShowWindow")
	setForegroundWindow      = user32.NewProc("SetForegroundWindow")
	findWindow               = user32.NewProc("FindWindowW")
	getWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	allowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	registerWindowMessage    = user32.NewProc("RegisterWindowMessageW")
	getModuleHandle          = kernel32.NewProc("GetModuleHandleW")
	loadCursor               = user32.NewProc("LoadCursorW")
	createIcon               = user32.NewProc("CreateIconFromResourceEx")
	destroyIcon              = user32.NewProc("DestroyIcon")
	notifyIcon               = shell32.NewProc("Shell_NotifyIconW")
	createPopupMenu          = user32.NewProc("CreatePopupMenu")
	appendMenu               = user32.NewProc("AppendMenuW")
	trackPopupMenu           = user32.NewProc("TrackPopupMenu")
	destroyMenu              = user32.NewProc("DestroyMenu")
	getCursorPos             = user32.NewProc("GetCursorPos")
	getClientRect            = user32.NewProc("GetClientRect")
	invalidateRect           = user32.NewProc("InvalidateRect")
	beginPaint               = user32.NewProc("BeginPaint")
	endPaint                 = user32.NewProc("EndPaint")
	fillRect                 = user32.NewProc("FillRect")
	getDC                    = user32.NewProc("GetDC")
	releaseDC                = user32.NewProc("ReleaseDC")
	getKeyState              = user32.NewProc("GetKeyState")
	createFont               = gdi32.NewProc("CreateFontW")
	selectObject             = gdi32.NewProc("SelectObject")
	deleteObject             = gdi32.NewProc("DeleteObject")
	createSolidBrush         = gdi32.NewProc("CreateSolidBrush")
	getTextExtent            = gdi32.NewProc("GetTextExtentPoint32W")
	setTextColor             = gdi32.NewProc("SetTextColor")
	setBkColor               = gdi32.NewProc("SetBkColor")
	extTextOut               = gdi32.NewProc("ExtTextOutW")
	getDeviceCaps            = gdi32.NewProc("GetDeviceCaps")
	createCompatibleDC       = gdi32.NewProc("CreateCompatibleDC")
	createCompatibleBitmap   = gdi32.NewProc("CreateCompatibleBitmap")
	deleteDC                 = gdi32.NewProc("DeleteDC")
	bitBlt                   = gdi32.NewProc("BitBlt")
)

const (
	wmClose           = 0x10
	wmDestroy         = 2
	wmSize            = 5
	wmPaint           = 0xf
	wmQueryEndSession = 0x11
	wmEndSession      = 0x16
	wmEraseBackground = 0x14
	wmKeyDown         = 0x100
	wmChar            = 0x102
	wmSysKeyDown      = 0x104
	wmContextMenu     = 0x7b
	wmTray            = 0x8001
	wmPresent         = 0x8002
	wmOpen            = 0x8003
	wmHide            = 0x8004
	wmDispose         = 0x8005
	wmRequestExit     = 0x8006
	menuOpen          = 1001
	menuExit          = 1002
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type message struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Procedure                          uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}
type notificationIcon struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                windows.GUID
	BalloonIcon         uintptr
}
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Rect               rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

func wide(s string) *uint16 { return windows.StringToUTF16Ptr(s) }
func copyWide(dst []uint16, s string) {
	encoded, _ := windows.UTF16FromString(s)
	copy(dst[:len(dst)-1], encoded)
}
func unsafeSizeWindowClass() uintptr      { return unsafe.Sizeof(windowClass{}) }
func unsafeSizeNotificationIcon() uintptr { return unsafe.Sizeof(notificationIcon{}) }
