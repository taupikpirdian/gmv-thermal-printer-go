package spooler

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	statusSpooler      = windows.NewLazySystemDLL("winspool.drv")
	openStatusPrinter  = statusSpooler.NewProc("OpenPrinterW")
	getStatusPrinter   = statusSpooler.NewProc("GetPrinterW")
	closeStatusPrinter = statusSpooler.NewProc("ClosePrinter")
)

func queryPrinterStatus(name string) string {
	if name == "" {
		return "not_installed"
	}
	encoded, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "unknown"
	}
	var handle windows.Handle
	ok, _, callErr := openStatusPrinter.Call(uintptr(unsafe.Pointer(encoded)), uintptr(unsafe.Pointer(&handle)), 0)
	if ok == 0 {
		if callErr == windows.ERROR_INVALID_PRINTER_NAME {
			return "not_installed"
		}
		if callErr == windows.ERROR_ACCESS_DENIED {
			return "access_denied"
		}
		return "unknown"
	}
	defer closeStatusPrinter.Call(uintptr(handle))
	// PRINTER_INFO_6 contains a single DWORD; no pointer-bearing buffer is needed.
	var flags, needed uint32
	ok, _, _ = getStatusPrinter.Call(uintptr(handle), 6, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 {
		return "unknown"
	}
	return windowsPrinterStatus(flags)
}
