package spooler

import (
	"context"
	"sync"
	"time"

	"other/go-printer-termal/domain"
)

type printerObservation struct{ status, detail string }

// StatusMonitor caches driver observations so the UI and MQTT heartbeat never wait on Windows.
type StatusMonitor struct {
	Settings     PrinterSettingsSource
	Observer     domain.RuntimeObserver
	dryRun       bool
	read         func(string) printerObservation
	refresh      chan struct{}
	changes      chan struct{}
	mu           sync.RWMutex
	name, status string
}

func NewStatusMonitor(settings PrinterSettingsSource, dryRun bool) *StatusMonitor {
	return &StatusMonitor{Settings: settings, dryRun: dryRun, read: queryPrinterObservation, refresh: make(chan struct{}, 1), status: "unknown", changes: make(chan struct{}, 1)}
}

func (p *StatusMonitor) Changes() <-chan struct{} { return p.changes }

func (p *StatusMonitor) Status() string {
	name := p.Settings.Current().PrinterName
	if name == "" {
		return "not_configured"
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if name != p.name {
		return "unknown"
	}
	return p.status
}

func (p *StatusMonitor) Refresh() {
	select {
	case p.refresh <- struct{}{}:
	default:
	}
}

func (p *StatusMonitor) update(name string, observation printerObservation) {
	status := observation.status
	if name != p.Settings.Current().PrinterName {
		return
	}
	p.mu.Lock()
	changed := p.name != name || p.status != status
	p.name, p.status = name, status
	p.mu.Unlock()
	if changed {
		select {
		case p.changes <- struct{}{}:
		default:
		}
	}
	// Republish each observation: a selection change can reset the dashboard
	// even if the cached result for this printer has not changed.
	domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: name, Value: status, Detail: observation.detail})
}

func (p *StatusMonitor) Run(ctx context.Context) error {
	if p.dryRun {
		<-ctx.Done()
		return nil
	}
	for ctx.Err() == nil {
		name := p.Settings.Current().PrinterName
		result := make(chan printerObservation, 1)
		read := p.read
		// A driver call can block indefinitely. Keep at most one in flight and allow
		// shutdown to leave that call behind; it owns its own handle and buffered result.
		go func() { result <- read(name) }()
		deadline := time.NewTimer(10 * time.Second)
		select {
		case <-ctx.Done():
			deadline.Stop()
			return nil
		case value := <-result:
			deadline.Stop()
			p.update(name, value)
		case <-deadline.C:
			p.update(name, printerObservation{status: "unknown", detail: "Winspool query timed out after 10s; waiting for driver"})
			// Keep the one existing query; do not launch another against a stuck driver.
			select {
			case <-ctx.Done():
				return nil
			case value := <-result:
				p.update(name, value)
			}
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-p.refresh:
			timer.Stop()
		case <-timer.C:
		}
	}
	return nil
}

// These flags are PRINTER_STATUS_* values returned by Winspool GetPrinter(level 6).
// A zero mask means no condition was reported by the spooler, not verified readiness.
func windowsPrinterStatus(flags uint32) string {
	for _, condition := range []struct {
		mask   uint32
		status string
	}{
		{0x10, "paper_out"}, {0x8, "paper_jam"},
		{0x2 | 0x4 | 0x20 | 0x40 | 0x800 | 0x20000 | 0x40000 | 0x80000 | 0x100000 | 0x200000 | 0x400000, "error"},
		{0x80 | 0x1000, "offline"}, {0x1, "paused"},
		{0x800000, "unknown"}, {0x400, "printing"},
	} {
		if flags&condition.mask != 0 {
			return condition.status
		}
	}
	if flags == 0 {
		return "ready"
	}
	return "unknown"
}
