// Package desktop owns the Windows window, notification icon and instance gate.
// It has no printer, MQTT or persistence dependencies.
package desktop

import "sync"

type Status struct {
	MQTT, Printer string
}

func (s Status) Connection() string {
	if s.MQTT == "connected" {
		return "Connected"
	}
	return "Disconnected"
}

func (s Status) PrinterLabel() string {
	switch s.Printer {
	case "online", "ready", "idle", "printing", "busy", "initializing", "waiting", "toner_low", "power_save":
		return "Online"
	case "offline", "not_installed", "paper_out", "paper_jam", "cover_open", "paused", "error", "manual_feed":
		return "Offline"
	default:
		return "Unknown"
	}
}

type Event struct {
	Key           string
	Text          string
	Width, Height int
}

// Host shares only immutable view data with its dedicated Windows message thread.
type Host struct {
	mu            sync.Mutex
	frame         string
	status        Status
	width, height int
	events        chan Event
	exit          chan struct{}
	done          chan struct{}
	drained       chan struct{}
	exitOnce      sync.Once
	drainOnce     sync.Once
	closeOnce     sync.Once
	native        *nativeHost
}

func (h *Host) Events() <-chan Event           { return h.events }
func (h *Host) ExitRequested() <-chan struct{} { return h.exit }
func (h *Host) Size() (int, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.width, h.height
}

func (h *Host) requestExit()     { h.exitOnce.Do(func() { close(h.exit) }) }
func (h *Host) ServicesStopped() { h.drainOnce.Do(func() { close(h.drained) }) }

func (h *Host) send(e Event) {
	select {
	case h.events <- e:
	default: // Never block the Windows message loop on UI rendering.
	}
}
