package spooler

import (
	"context"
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
		{0, "idle (spooler)"}, {0x80, "offline"}, {0x10, "paper_out"}, {0x8, "paper_jam"},
		{0x400000, "cover_open"}, {1, "paused"}, {2, "error"}, {0x400, "printing"},
		{0x200, "busy"}, {0x8000, "initializing"}, {0x800000, "unknown"},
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
	p.read = func(name string) string {
		if name == "EPSON TM-U220 Receipt" {
			return "offline"
		}
		if name == "TM-U220IIB" {
			return "paper_out"
		}
		t.Fatal("unexpected printer name")
		return "unknown"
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
	p.update("EPSON TM-U220 Receipt", "printing")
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
	p.read = func(string) string { close(entered); <-release; return "offline" }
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
	p.read = func(string) string { t.Error("dry run accessed physical printer"); return "offline" }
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
	p.update(selected.name, "offline")
	selected.name = "TM-U220IIB"
	m.SetPrinterSettings(selected.Current(), true)
	selected.name = "EPSON TM-U220 Receipt"
	m.SetPrinterSettings(selected.Current(), true)
	// No probe for B finished; A still has the same cached result as before.
	p.update(selected.name, "offline")
	if m.Snapshot().Printer != p.Status() || m.Snapshot().Printer != "offline" {
		t.Fatal("switching A to B to A left the dashboard inconsistent with the status cache")
	}
}
