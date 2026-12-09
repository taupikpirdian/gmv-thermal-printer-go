package spooler

import (
	"encoding/binary"
	"fmt"
)

// readPrinterFlags uses the lightweight status query first, then the detailed
// queue information if that query fails. Buffer sizes are bounded before allocation.
func readPrinterFlags(get func(uint32, []byte) (uint32, error), pointerSize int) (uint32, string, error) {
	buffer := make([]byte, 4)
	size, firstErr := get(6, buffer)
	if firstErr == nil && size != 4 {
		firstErr = fmt.Errorf("incomplete status buffer: %d bytes", size)
	}
	if firstErr == nil {
		return binary.LittleEndian.Uint32(buffer), "GetPrinterW(level=6)", nil
	}
	// PRINTER_INFO_2 contains 13 pointers followed by 8 DWORDs. Status is DWORD 6.
	statusOffset := 13*pointerSize + 5*4
	needed, err := get(2, nil)
	if needed < uint32(statusOffset+12) || needed > 1024*1024 {
		return 0, "", fmt.Errorf("GetPrinterW(level=6): %v; GetPrinterW(level=2): invalid buffer size %d (%v)", firstErr, needed, err)
	}
	buffer = make([]byte, needed)
	if size, err = get(2, buffer); err != nil {
		return 0, "", fmt.Errorf("GetPrinterW(level=6): %v; GetPrinterW(level=2): %w", firstErr, err)
	}
	if size < uint32(statusOffset+4) || size > uint32(len(buffer)) {
		return 0, "", fmt.Errorf("GetPrinterW(level=2): incomplete status buffer: %d bytes", size)
	}
	return binary.LittleEndian.Uint32(buffer[statusOffset:]), "GetPrinterW(level=2)", nil
}
