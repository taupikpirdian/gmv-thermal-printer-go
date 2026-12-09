package spooler

import (
	"encoding/binary"
	"errors"
	"fmt"
	"other/go-printer-termal/domain"
	"unicode/utf16"
)

var errPrinterBuffer = errors.New("printer buffer too small")

func readEnumeration(get func([]byte) (uint32, uint32, error)) ([]byte, uint32, error) {
	var buffer []byte
	for attempt := 0; attempt < 4; attempt++ {
		needed, count, err := get(buffer)
		if err == nil {
			return buffer, count, nil
		}
		if !errors.Is(err, errPrinterBuffer) {
			return nil, 0, err
		}
		if needed == 0 || needed > 16*1024*1024 {
			return nil, 0, fmt.Errorf("EnumPrintersW: invalid buffer size %d", needed)
		}
		buffer = make([]byte, needed)
	}
	return nil, 0, errors.New("EnumPrintersW: printer list kept changing; refresh again")
}

// Decode addresses as offsets in the returned buffer. No unchecked native pointer
// is dereferenced. PRINTER_INFO_2 has 13 pointers and 8 DWORDs, aligned to pointer size.
func decodePrinterInfo2(buffer []byte, base uint64, pointerSize int, count uint32) ([]domain.DiscoveredPrinter, error) {
	if pointerSize != 4 && pointerSize != 8 {
		return nil, errors.New("invalid printer pointer size")
	}
	stride := (13*pointerSize + 32 + pointerSize - 1) / pointerSize * pointerSize
	if uint64(count)*uint64(stride) > uint64(len(buffer)) {
		return nil, errors.New("EnumPrintersW: invalid queue count")
	}
	readString := func(offset int) (string, error) {
		var address uint64
		if pointerSize == 4 {
			address = uint64(binary.LittleEndian.Uint32(buffer[offset:]))
		} else {
			address = binary.LittleEndian.Uint64(buffer[offset:])
		}
		if address == 0 {
			return "", nil
		}
		if address < base || address-base >= uint64(len(buffer)) || (address-base)%2 != 0 {
			return "", errors.New("EnumPrintersW: invalid string address")
		}
		units := []uint16{}
		for i := int(address - base); i+1 < len(buffer); i += 2 {
			unit := binary.LittleEndian.Uint16(buffer[i:])
			if unit == 0 {
				return string(utf16.Decode(units)), nil
			}
			units = append(units, unit)
		}
		return "", errors.New("EnumPrintersW: unterminated string")
	}
	printers := make([]domain.DiscoveredPrinter, 0, count)
	seen := make(map[string]bool)
	for i := 0; i < int(count); i++ {
		offset := i * stride
		name, err := readString(offset + pointerSize)
		if err != nil {
			return nil, err
		}
		port, err := readString(offset + 3*pointerSize)
		if err != nil {
			return nil, err
		}
		driver, err := readString(offset + 4*pointerSize)
		if err != nil {
			return nil, err
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		flags := binary.LittleEndian.Uint32(buffer[offset+13*pointerSize+20:])
		printers = append(printers, domain.DiscoveredPrinter{Name: name, DriverName: driver, PortName: port, Status: windowsPrinterStatus(flags)})
	}
	return printers, nil
}
