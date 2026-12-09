package spooler

import (
	"context"
	"strings"
	"testing"
	"time"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/monitor"
)

type selectedPrinter struct{ name string }

func (s *selectedPrinter) Current() domain.PrinterSettings {
	return domain.PrinterSettings{PrinterName: s.name}
}

func TestWindowsPrinterStatusMapping(t *testing.T) {
	for _, tc := range []struct {
		flags uint32
		want  string
	}{
		{0, "ready"}, {0x80, "offline"}, {0x10, "paper_out"}, {0x8, "paper_jam"},
		{0x400000, "error"}, {1, "paused"}, {2, "error"}, {0x400, "printing"},
		{0x200, "unknown"}, {0x8000, "unknown"}, {0x800000, "unknown"},
		{0x80 | 0x400, "offline"}, {0x10 | 0x400, "paper_out"}, {0x80000000, "unknown"},
	} {
		if got := windowsPrinterStatus(tc.flags); got != tc.want {
			t.Fatalf("flags %x: got %q, want %q", tc.flags, got, tc.want)
		}
	}
}

func TestStatusMonitorTracksBothSelectedPrinterNames(t *testing.T) {
	selected := &selectedPrinter{name: "EPSON TM-U220 Receipt"}
	m := monitor.New(monitor.Info{}, 0, nil)
	m.SetPrinterSettings(selected.Current(), false)
	p := NewStatusMonitor(selected, false)
	p.Observer = m
	p.read = func(name string) printerObservation {
		if name == "EPSON TM-U220 Receipt" {
			return printerObservation{status: "offline"}
		}
		if name == "TM-U220IIB" {
			return printerObservation{status: "paper_out"}
		}
		t.Fatal("unexpected printer name")
		return printerObservation{status: "unknown"}
	}
	p.update(selected.name, p.read(selected.name))
	if p.Status() != "offline" || m.Snapshot().Printer != "offline" {
		t.Fatal("first USB printer status missing")
	}
	selected.name = "TM-U220IIB"
	m.SetPrinterSettings(selected.Current(), false)
	if p.Status() != "unknown" {
		t.Fatal("old printer status carried into newly selected printer")
	}
	p.update("EPSON TM-U220 Receipt", printerObservation{status: "printing"})
	if p.Status() != "unknown" {
		t.Fatal("late probe overwrote selected printer")
	}
	p.update(selected.name, p.read(selected.name))
	if p.Status() != "paper_out" || m.Snapshot().Printer != "paper_out" {
		t.Fatal("second USB printer status missing")
	}
}

func TestStatusMonitorCancellationDoesNotWaitForBlockedDriver(t *testing.T) {
	p := NewStatusMonitor(&selectedPrinter{name: "TM-U220IIB"}, false)
	entered, release := make(chan struct{}), make(chan struct{})
	p.read = func(string) printerObservation {
		close(entered)
		<-release
		return printerObservation{status: "offline"}
	}
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("status not checked on startup")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("blocked printer driver prevented shutdown")
	}
}

func TestStatusMonitorDryRunDoesNotAccessPrinter(t *testing.T) {
	p := NewStatusMonitor(&selectedPrinter{name: "DO-NOT-OPEN"}, true)
	p.read = func(string) printerObservation {
		t.Error("dry run accessed physical printer")
		return printerObservation{status: "offline"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if p.Status() != "unknown" {
		t.Fatal("dry run inferred physical printer readiness")
	}
}

func TestPrinterSelectionRoundTripRestoresCachedStatus(t *testing.T) {
	selected := &selectedPrinter{name: "EPSON TM-U220 Receipt"}
	m := monitor.New(monitor.Info{}, 0, nil)
	m.SetPrinterSettings(selected.Current(), true)
	p := NewStatusMonitor(selected, false)
	p.Observer = m
	p.update(selected.name, printerObservation{status: "offline"})
	selected.name = "TM-U220IIB"
	m.SetPrinterSettings(selected.Current(), true)
	selected.name = "EPSON TM-U220 Receipt"
	m.SetPrinterSettings(selected.Current(), true)
	// No probe for B finished; A still has the same cached result as before.
	p.update(selected.name, printerObservation{status: "offline"})
	if m.Snapshot().Printer != p.Status() || m.Snapshot().Printer != "offline" {
		t.Fatal("switching A to B to A left the dashboard inconsistent with the status cache")
	}
}

func TestPrinterObservationLogsUnknownCauseAndRecoveryWithoutRepeating(t *testing.T) {
	selected := &selectedPrinter{name: "EPSON TM-U220 Receipt"}
	m := monitor.New(monitor.Info{}, 0, nil)
	m.SetPrinterSettings(selected.Current(), true)
	p := NewStatusMonitor(selected, false)
	p.Observer = m
	failure := printerObservation{status: "unknown", detail: "GetPrinterW(level=6): access denied; GetPrinterW(level=2): access denied"}
	p.update(selected.name, failure)
	p.update(selected.name, failure)
	logs := m.Snapshot().Logs
	if len(logs) != 1 || logs[0].Level != "warn" || !strings.Contains(logs[0].Message, "access denied") || !strings.Contains(logs[0].Message, selected.name) {
		t.Fatalf("missing or repeated diagnostic: %+v", logs)
	}
	p.update(selected.name, printerObservation{status: "ready", detail: "source=GetPrinterW(level=2) | flags=0x00000000"})
	s := m.Snapshot()
	if s.Printer != "ready" || p.Status() != s.Printer || len(s.Logs) != 2 || !strings.Contains(s.Logs[1].Message, "flags=0x00000000") {
		t.Fatalf("missing recovery: %+v", s)
	}
}

func TestStatusFaultsTakePriorityOverActivity(t *testing.T) {
	for _, flags := range []uint32{0x2 | 0x400, 0x20 | 0x400, 0x20000 | 0x400, 0x400000 | 0x400} {
		if got := windowsPrinterStatus(flags); got != "error" {
			t.Fatalf("flags %x: %s", flags, got)
		}
	}
	p := NewStatusMonitor(&selectedPrinter{}, false)
	if p.Status() != "not_configured" {
		t.Fatal("empty selection must be not_configured")
	}
}

func TestStatusChangesAreCoalescedAndIndependentFromReads(t *testing.T) {
	selected := &selectedPrinter{name: "Custom"}
	p := NewStatusMonitor(selected, false)
	p.update(selected.name, printerObservation{status: "ready"})
	select {
	case <-p.Changes():
	default:
		t.Fatal("no heartbeat notification")
	}
	p.update(selected.name, printerObservation{status: "ready", detail: "new flags"})
	select {
	case <-p.Changes():
		t.Fatal("duplicate heartbeat notification")
	default:
	}
	p.update(selected.name, printerObservation{status: "offline"})
	p.update(selected.name, printerObservation{status: "paper_out"})
	select {
	case <-p.Changes():
	default:
		t.Fatal("lost notification")
	}
	select {
	case <-p.Changes():
		t.Fatal("changes not coalesced")
	default:
	}
}
