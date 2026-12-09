package spooler

import (
	"context"
	"encoding/binary"
	"errors"
	"other/go-printer-termal/domain"
	"runtime"
	"testing"
	"time"
	"unicode/utf16"
)

func TestDecodePrinterQueuesPreservesUnicodeAndMetadata(t *testing.T) {
	for _, size := range []int{4, 8} {
		stride := (13*size + 32 + size - 1) / size * size
		buf := make([]byte, stride)
		base := uint64(0x1000)
		put := func(field int, text string) {
			offset := len(buf)
			for _, r := range append(utf16.Encode([]rune(text)), 0) {
				buf = binary.LittleEndian.AppendUint16(buf, r)
			}
			if size == 4 {
				binary.LittleEndian.PutUint32(buf[field*size:], uint32(base)+uint32(offset))
			} else {
				binary.LittleEndian.PutUint64(buf[field*size:], base+uint64(offset))
			}
		}
		put(1, "  Kasir 日本語 🖨  ")
		put(3, "USB001")
		put(4, "Custom Driver")
		binary.LittleEndian.PutUint32(buf[13*size+20:], 0x10)
		got, err := decodePrinterInfo2(buf, base, size, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Name != "  Kasir 日本語 🖨  " || got[0].PortName != "USB001" || got[0].DriverName != "Custom Driver" || got[0].Status != "paper_out" {
			t.Fatalf("bad metadata: %+v", got)
		}
		if _, err := decodePrinterInfo2(buf, base+100000, size, 1); err == nil {
			t.Fatal("out of buffer pointer accepted")
		}
		if _, err := decodePrinterInfo2(buf, base, size, 9999); err == nil {
			t.Fatal("invalid count accepted")
		}
	}
}

func TestDiscoveryEmptyFailureAndGrowingBuffer(t *testing.T) {
	if b, n, e := readEnumeration(func([]byte) (uint32, uint32, error) { return 0, 0, nil }); e != nil || len(b) != 0 || n != 0 {
		t.Fatal("empty list failed")
	}
	stopped := errors.New("spooler unavailable")
	if _, _, e := readEnumeration(func([]byte) (uint32, uint32, error) { return 0, 0, stopped }); !errors.Is(e, stopped) {
		t.Fatal("spooler failure hidden")
	}
	if _, _, e := readEnumeration(func([]byte) (uint32, uint32, error) { return 1 << 30, 0, errPrinterBuffer }); e == nil {
		t.Fatal("unbounded allocation")
	}
	calls := 0
	b, n, e := readEnumeration(func(buf []byte) (uint32, uint32, error) {
		calls++
		if len(buf) < 64 {
			return 64, 0, errPrinterBuffer
		}
		return 64, 1, nil
	})
	if e != nil || len(b) != 64 || n != 1 || calls != 2 {
		t.Fatal("resize failed")
	}
}

func TestCatalogTimeoutDoesNotAccumulateBlockedScans(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	c := NewCatalog()
	c.discover = func() ([]domain.DiscoveredPrinter, error) { close(started); <-release; return nil, nil }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Discover(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	<-started
	if _, err := c.Discover(context.Background()); !errors.Is(err, ErrPrinterBusy) {
		t.Fatal("blocked call duplicated", err)
	}
}

func TestCatalogValidationPropagatesQueueAndAccessErrors(t *testing.T) {
	c := NewCatalog()
	want := errors.New("OpenPrinterW: access denied")
	name := "  Custom 日本語  "
	c.validate = func(got string) error {
		if got != name {
			t.Error("queue normalized")
		}
		return want
	}
	if err := c.Validate(name); !errors.Is(err, want) {
		t.Fatal("validation error hidden", err)
	}
	c.validate = func(string) error { return nil }
	if err := c.Validate(name); err != nil {
		t.Fatal(err)
	}
}

// Delay select's channel evaluation until the native call has completed. Both
// cancellation and completion can then be ready, as when a caller is descheduled.
type completedNativeContext struct {
	context.Context
	finished <-chan struct{}
}

func (c completedNativeContext) Done() <-chan struct{} {
	<-c.finished
	runtime.Gosched()
	return c.Context.Done()
}
func TestCatalogRejectsCompletionAfterCancellation(t *testing.T) {
	for i := 0; i < 100; i++ {
		base, cancel := context.WithCancel(context.Background())
		finished := make(chan struct{})
		ctx := completedNativeContext{Context: base, finished: finished}
		c := NewCatalog()
		err := c.call(ctx, func() error { cancel(); close(finished); return nil })
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("late success accepted: %v", err)
		}
	}
}
