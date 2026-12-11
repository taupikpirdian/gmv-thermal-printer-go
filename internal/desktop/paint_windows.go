//go:build windows

package desktop

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"unsafe"
)

func (n *nativeHost) initDrawing() error {
	dc, _, _ := getDC.Call(n.hwnd)
	if dc == 0 {
		return fmt.Errorf("get desktop drawing context")
	}
	defer releaseDC.Call(n.hwnd, dc)
	dpi, _, _ := getDeviceCaps.Call(dc, 90) // LOGPIXELSY
	if dpi == 0 {
		dpi = 96
	}
	height := int32(16 * dpi / 96)
	for _, weight := range []uintptr{400, 700} {
		font, _, err := createFont.Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0x31, uintptr(unsafe.Pointer(wide("Consolas"))))
		if font == 0 {
			n.closeDrawing()
			return fmt.Errorf("create dashboard font: %w", err)
		}
		if weight == 400 {
			n.font = font
		} else {
			n.boldFont = font
		}
	}
	old, _, _ := selectObject.Call(dc, n.font)
	var extent point
	getTextExtent.Call(dc, uintptr(unsafe.Pointer(wide("M"))), 1, uintptr(unsafe.Pointer(&extent)))
	selectObject.Call(dc, old)
	n.cellWidth, n.cellHeight = max(1, extent.X), max(height+3, extent.Y+2)
	n.brush, _, _ = createSolidBrush.Call(uintptr(palette[0]))
	if n.brush == 0 {
		n.closeDrawing()
		return fmt.Errorf("create dashboard background")
	}
	return nil
}

func (n *nativeHost) closeDrawing() {
	for _, object := range []uintptr{n.font, n.boldFont, n.brush} {
		if object != 0 {
			deleteObject.Call(object)
		}
	}
	n.font, n.boldFont, n.brush = 0, 0, 0
}

func (h *Host) resize() {
	var r rect
	getClientRect.Call(h.native.hwnd, uintptr(unsafe.Pointer(&r)))
	w := max(1, int(r.Right-r.Left-16)/int(h.native.cellWidth))
	height := max(1, int(r.Bottom-r.Top-16)/int(h.native.cellHeight))
	h.mu.Lock()
	h.width, h.height = w, height
	h.mu.Unlock()
	h.send(Event{Width: w, Height: height})
	invalidateRect.Call(h.native.hwnd, 0, 0)
}

func (h *Host) paint(hwnd uintptr) {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	n := h.native
	if n.font == 0 {
		return
	}
	var client rect
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	// Paint offscreen so periodic runtime updates do not flash a blank frame.
	screen := dc
	buffer, _, _ := createCompatibleDC.Call(screen)
	if buffer != 0 {
		bitmap, _, _ := createCompatibleBitmap.Call(screen, uintptr(max(1, client.Right)), uintptr(max(1, client.Bottom)))
		if bitmap != 0 {
			previous, _, _ := selectObject.Call(buffer, bitmap)
			dc = buffer
			defer func() {
				bitBlt.Call(screen, 0, 0, uintptr(client.Right), uintptr(client.Bottom), buffer, 0, 0, 0x00cc0020)
				selectObject.Call(buffer, previous)
				deleteObject.Call(bitmap)
				deleteDC.Call(buffer)
			}()
		} else {
			deleteDC.Call(buffer)
		}
	}
	fillRect.Call(dc, uintptr(unsafe.Pointer(&client)), n.brush)
	h.mu.Lock()
	frame := h.frame
	h.mu.Unlock()
	if frame == "" {
		frame = "Starting GMV Print Agent..."
	}
	old, _, _ := selectObject.Call(dc, n.font)
	defer selectObject.Call(dc, old)
	for _, s := range layoutFrame(frame) {
		x, y := int32(8)+int32(s.x)*n.cellWidth, int32(8)+int32(s.y)*n.cellHeight
		if x >= client.Right || y >= client.Bottom {
			continue
		}
		fg, bg := s.style.fg, s.style.bg
		if s.style.bold && fg == palette[7] {
			fg = palette[15]
		}
		if s.style.reverse {
			fg, bg = bg, fg
		}
		font := n.font
		if s.style.bold {
			font = n.boldFont
		}
		selectObject.Call(dc, font)
		setTextColor.Call(dc, uintptr(fg))
		setBkColor.Call(dc, uintptr(bg))
		r := rect{Left: x, Top: y, Right: x + int32(s.cells)*n.cellWidth, Bottom: y + n.cellHeight}
		text, _ := windows.UTF16FromString(s.text)
		// Opaque clipped cells retain terminal spacing, including wide graphemes.
		extTextOut.Call(dc, uintptr(x), uintptr(y), 6, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), 0)
		runtime.KeepAlive(text)
	}
}
