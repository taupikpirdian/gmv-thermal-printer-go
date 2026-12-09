//go:build windows

package spooler

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"other/go-printer-termal/domain"
	"runtime"
	"sort"
	"unsafe"
)

var enumPrinters = statusSpooler.NewProc("EnumPrintersW")
var getDefaultPrinter = statusSpooler.NewProc("GetDefaultPrinterW")

func discoverPrinters() ([]domain.DiscoveredPrinter, error) {
	buffer, count, err := readEnumeration(func(buffer []byte) (uint32, uint32, error) {
		var address *byte
		if len(buffer) > 0 {
			address = &buffer[0]
		}
		var needed, returned uint32
		ok, _, callErr := enumPrinters.Call(0x2|0x4, 0, 2, uintptr(unsafe.Pointer(address)), uintptr(len(buffer)), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
		runtime.KeepAlive(buffer)
		if ok != 0 {
			return needed, returned, nil
		}
		if errors.Is(callErr, windows.ERROR_INSUFFICIENT_BUFFER) {
			return needed, returned, errPrinterBuffer
		}
		return needed, returned, fmt.Errorf("EnumPrintersW (Windows Print Spooler): %w", callErr)
	})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return []domain.DiscoveredPrinter{}, nil
	}
	if len(buffer) == 0 {
		return nil, errors.New("EnumPrintersW: missing queue buffer")
	}
	printers, err := decodePrinterInfo2(buffer, uint64(uintptr(unsafe.Pointer(&buffer[0]))), int(unsafe.Sizeof(uintptr(0))), count)
	runtime.KeepAlive(buffer)
	if err != nil {
		return nil, err
	}
	defaultName := defaultPrinterName()
	for i := range printers {
		printers[i].Default = printers[i].Name == defaultName
	}
	sort.Slice(printers, func(i, j int) bool { return printers[i].Name < printers[j].Name })
	return printers, nil
}

func defaultPrinterName() string {
	var needed uint32
	getDefaultPrinter.Call(0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 || needed > 32768 {
		return ""
	}
	buffer := make([]uint16, needed)
	ok, _, _ := getDefaultPrinter.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&needed)))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buffer)
}

func openPrinterHandle(name string) (windows.Handle, error) {
	if name == "" {
		return 0, errors.New("no printer configured; choose a queue in P — Printer Settings")
	}
	encoded, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var handle windows.Handle
	ok, _, callErr := openStatusPrinter.Call(uintptr(unsafe.Pointer(encoded)), uintptr(unsafe.Pointer(&handle)), 0)
	runtime.KeepAlive(encoded)
	if ok == 0 {
		return 0, fmt.Errorf("OpenPrinterW: %w", callErr)
	}
	return handle, nil
}
func validatePrinter(name string) error {
	handle, err := openPrinterHandle(name)
	if err != nil {
		return err
	}
	defer closeStatusPrinter.Call(uintptr(handle))
	return nil
}
