package spooler

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

func TestPrinterFlagsFallbackReadsLevelTwoStatus(t *testing.T) {
	for _, pointerSize := range []int{4, 8} {
		for _, flags := range []uint32{0, 0x80, 0x10} {
			get := func(level uint32, buffer []byte) (uint32, error) {
				if level == 6 {
					return 0, errors.New("level 6 unsupported")
				}
				size := uint32(13*pointerSize + 8*4)
				if len(buffer) == 0 {
					return size, errors.New("insufficient buffer")
				}
				binary.LittleEndian.PutUint32(buffer[13*pointerSize+5*4:], flags)
				return size, nil
			}
			got, source, err := readPrinterFlags(get, pointerSize)
			if err != nil || got != flags || source != "GetPrinterW(level=2)" {
				t.Fatalf("size %d: flags %x, source %s, error %v", pointerSize, got, source, err)
			}
		}
	}
}

func TestPrinterFlagsKeepsLevelSixSuccessAndReportsBothFailures(t *testing.T) {
	got, _, err := readPrinterFlags(func(level uint32, buffer []byte) (uint32, error) {
		if level != 6 {
			t.Fatal("unnecessary fallback")
		}
		binary.LittleEndian.PutUint32(buffer, 0x400)
		return 4, nil
	}, 8)
	if err != nil || got != 0x400 {
		t.Fatalf("flags %x: %v", got, err)
	}
	_, _, err = readPrinterFlags(func(level uint32, buffer []byte) (uint32, error) { return 0, errors.New("access denied") }, 8)
	if err == nil || !strings.Contains(err.Error(), "level=6") || !strings.Contains(err.Error(), "level=2") {
		t.Fatalf("missing diagnostic: %v", err)
	}
}

func TestPrinterFlagsRejectsInvalidFallbackBufferSizes(t *testing.T) {
	for _, size := range []uint32{0, 4, 2 * 1024 * 1024} {
		_, _, err := readPrinterFlags(func(level uint32, buffer []byte) (uint32, error) { return size, errors.New("failure") }, 8)
		if err == nil {
			t.Fatalf("accepted invalid size %d", size)
		}
	}
}

func TestPrinterFlagsRejectsSuccessfulButIncompleteDriverReply(t *testing.T) {
	for _, size := range []uint32{0, 1, 3} {
		_, _, err := readPrinterFlags(func(level uint32, buffer []byte) (uint32, error) { return size, nil }, 8)
		if err == nil {
			t.Fatalf("incomplete driver status %d treated as ready", size)
		}
	}
}
