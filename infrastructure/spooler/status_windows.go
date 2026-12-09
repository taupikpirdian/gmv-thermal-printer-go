package spooler

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	statusSpooler      = windows.NewLazySystemDLL("winspool.drv")
	openStatusPrinter  = statusSpooler.NewProc("OpenPrinterW")
	getStatusPrinter   = statusSpooler.NewProc("GetPrinterW")
	closeStatusPrinter = statusSpooler.NewProc("ClosePrinter")
)

func queryPrinterObservation(name string) printerObservation {
	if name == "" {
		return printerObservation{status: "not_installed", detail: "no printer selected"}
	}
	encoded, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return printerObservation{status: "unknown", detail: "invalid printer name encoding"}
	}
	var handle windows.Handle
	ok, _, callErr := openStatusPrinter.Call(uintptr(unsafe.Pointer(encoded)), uintptr(unsafe.Pointer(&handle)), 0)
	if ok == 0 {
		if callErr == windows.ERROR_INVALID_PRINTER_NAME {
			return printerObservation{status: "not_installed", detail: fmt.Sprintf("OpenPrinterW: %v", callErr)}
		}
		if callErr == windows.ERROR_ACCESS_DENIED {
			return printerObservation{status: "access_denied", detail: fmt.Sprintf("OpenPrinterW: %v", callErr)}
		}
		return printerObservation{status: "unknown", detail: fmt.Sprintf("OpenPrinterW: %v", callErr)}
	}
	defer closeStatusPrinter.Call(uintptr(handle))
	flags, source, err := readPrinterFlags(func(level uint32, buffer []byte) (uint32, error) {
		var address *byte
		if len(buffer) > 0 {
			address = &buffer[0]
		}
		var needed uint32
		ok, _, callErr := getStatusPrinter.Call(uintptr(handle), uintptr(level), uintptr(unsafe.Pointer(address)), uintptr(len(buffer)), uintptr(unsafe.Pointer(&needed)))
		runtime.KeepAlive(buffer)
		if ok == 0 {
			return needed, callErr
		}
		return needed, nil
	}, int(unsafe.Sizeof(uintptr(0))))
	if err != nil {
		return printerObservation{status: "unknown", detail: err.Error()}
	}
	return printerObservation{status: windowsPrinterStatus(flags), detail: fmt.Sprintf("source=%s | flags=0x%08x", source, flags)}
}
