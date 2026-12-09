// Package monitor projects runtime events into bounded, concurrency-safe UI state.
package monitor

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"other/go-printer-termal/domain"
)

const LogLimit = 200
const ActivityLimit = 8

type Info struct {
	DeviceName, DeviceID, ClientID, Version string
	Hostname                                string
	BrokerURL, Topic, LogPath               string
	PrinterStatus, PairingStatus            string
	DryRun, Legacy                          bool
}
type Statistics struct {
	Received, Pending, Processing, Processed, Failed, Duplicate uint64
	Submitted, Verified, Simulated, Uncertain                   uint64
}
type Entry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}
type Snapshot struct {
	Info                       Info
	StartedAt                  time.Time
	MQTT, Subscription         string
	Printer, Pairing           string
	PairedBrowsers             int
	PairingKnown, PairingStale bool
	PairingCheckedAt           time.Time
	LastHeartbeat              time.Time
	ReconnectAttempts          uint64
	Stats                      Statistics
	Activity, Logs             []Entry
	DroppedLogs                uint64
	Stopping                   bool
	HasConnected               bool
	PrintPhase                 domain.RuntimeKind
	PrintStatus                domain.JobStatus
	PrintUpdatedAt             time.Time
	PrinterSettings            domain.PrinterSettings
	PrinterSettingsSaved       bool
}

func (s Snapshot) Overall() string {
	if s.Stopping {
		return "Stopping"
	}
	if s.MQTT == "connected" && s.Subscription == "active" {
		return "Online"
	}
	if s.MQTT == "connecting" || s.MQTT == "reconnecting" {
		return "Connecting"
	}
	return "Offline"
}

type Monitor struct {
	mu                  sync.RWMutex
	state               Snapshot
	changes             chan struct{}
	events              chan Entry
	secrets             []string
	connectionAttempts  uint64
	printerDetail       string
	printerObserved     bool
	pending, processing int64
}

func New(info Info, pending int, secrets []string) *Monitor {
	info.BrokerURL = SafeBroker(info.BrokerURL)
	info.DeviceName = clean(info.DeviceName)
	info.Hostname = clean(info.Hostname)
	info.DeviceID = clean(info.DeviceID)
	info.ClientID = clean(info.ClientID)
	info.Topic = clean(info.Topic)
	info.Version = clean(info.Version)
	info.LogPath = clean(info.LogPath)
	if info.PrinterStatus == "" {
		info.PrinterStatus = "unknown"
	}
	if info.PairingStatus == "" {
		info.PairingStatus = "unavailable"
	}
	if pending < 0 {
		pending = 0
	}
	return &Monitor{state: Snapshot{Info: info, StartedAt: time.Now(), MQTT: "disconnected", Subscription: "inactive", Printer: info.PrinterStatus, Pairing: info.PairingStatus}, pending: int64(pending), changes: make(chan struct{}, 1), events: make(chan Entry, 256), secrets: append([]string(nil), secrets...)}
}
func (m *Monitor) Changes() <-chan struct{} { return m.changes }
func (m *Monitor) Events() <-chan Entry     { return m.events }
func (m *Monitor) notify() {
	select {
	case m.changes <- struct{}{}:
	default:
	}
}
func boundedAppend(entries []Entry, e Entry, limit int) []Entry {
	if len(entries) == limit {
		copy(entries, entries[1:])
		entries[len(entries)-1] = e
		return entries
	}
	return append(entries, e)
}
func (m *Monitor) add(level, message string, at time.Time, activity bool) Entry {
	return m.addEntry(Entry{Timestamp: at, Level: level, Message: m.Redact(message)}, activity)
}

func (m *Monitor) addEntry(e Entry, activity bool) Entry {
	m.state.Logs = boundedAppend(m.state.Logs, e, LogLimit)
	if activity {
		m.state.Activity = boundedAppend(m.state.Activity, e, ActivityLimit)
	}
	select {
	case m.events <- e:
	default:
		m.state.DroppedLogs++
	}
	return e
}

func (m *Monitor) Emit(e domain.RuntimeEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	s := &m.state
	level, message := "info", ""
	switch e.Kind {
	case domain.MQTTConnecting:
		s.MQTT = "connecting"
		s.Subscription = "inactive"
		if m.connectionAttempts > 0 {
			s.ReconnectAttempts++
		}
		m.connectionAttempts++
		message = "Connecting to MQTT broker"
	case domain.MQTTConnected:
		s.HasConnected = true
		s.MQTT = "connected"
		s.Subscription = "inactive"
		message = "MQTT connected; awaiting subscription"
	case domain.MQTTSubscribed:
		s.Subscription = "active"
		message = "Device subscription active (QoS 1)"
	case domain.MQTTDisconnected:
		s.MQTT = "disconnected"
		s.Subscription = "inactive"
		level = "warn"
		message = "MQTT disconnected"
	case domain.MQTTReconnecting:
		s.MQTT = "reconnecting"
		s.Subscription = "inactive"
		level = "warn"
		message = "MQTT unavailable; reconnect scheduled"
		if e.Value != "" {
			message += " | reason=" + e.Value
		}
	case domain.HeartbeatSent:
		s.LastHeartbeat = e.At
	case domain.CommandReceived:
		m.addEntry(Entry{Timestamp: e.At, Level: "info", Message: "Print command received | payload=" + m.redactFull(e.Value)}, false)
		m.notify()
		return
	case domain.JobAccepted:
		s.Stats.Received++
		m.pending++
		message = "Print job received and queued"
	case domain.JobStarted:
		m.pending--
		m.processing++
		s.PrintPhase = domain.JobStarted
		s.PrintStatus = domain.JobProcessing
		s.PrintUpdatedAt = e.At
		message = "Print job processing"
	case domain.JobSubmitting:
		s.PrintPhase = domain.JobSubmitting
		s.PrintUpdatedAt = e.At
		message = "Sending invoice to printer"
	case domain.JobDuplicated:
		s.Stats.Duplicate++
		level = "warn"
		message = "Duplicate job ignored; no reprint"
	case domain.JobFinished:
		m.processing--
		s.Stats.Processed++
		s.PrintPhase = domain.JobFinished
		s.PrintStatus = e.Status
		s.PrintUpdatedAt = e.At
		switch e.Status {
		case domain.JobSuccess:
			if s.Info.DryRun {
				s.Stats.Simulated++
				message = "Dry run completed; no physical printing"
			} else {
				s.Stats.Verified++
				message = "Physical printing verified"
			}
		case domain.JobSubmitted:
			if s.Info.DryRun {
				s.Stats.Simulated++
				level = "warn"
				message = "Dry run rendered; no physical printing"
			} else {
				s.Stats.Submitted++
				message = "Submitted to spooler; physical output unverified"
			}
		case domain.JobFailed:
			s.Stats.Failed++
			level = "error"
			message = "Print job failed before submission"
		case domain.JobUncertain:
			s.Stats.Failed++
			s.Stats.Uncertain++
			level = "error"
			message = "Print outcome uncertain; manual reconciliation required"
		}
	case domain.CommandRejected:
		level = "warn"
		message = "Invalid print command rejected"
	case domain.ServiceStopping:
		s.Stopping = true
		level = "warn"
		message = "Graceful shutdown requested; waiting for services"
	case domain.TestPrintStarted:
		message = "Test print started"
		if s.Info.DryRun {
			message = "Test print simulation started"
		}
	case domain.TestPrintFinished:
		message = fmt.Sprintf("Test print finished | status=%s | reason=%s", e.Status, e.Value)
		if e.Status == domain.JobFailed || e.Status == domain.JobUncertain {
			level = "warn"
		}
	case domain.PrinterChanged:
		if e.PrinterName != s.PrinterSettings.PrinterName {
			break
		}
		if s.Printer == clean(e.Value) && m.printerObserved {
			break
		}
		m.printerObserved = true
		previous := s.Printer
		s.Printer = clean(e.Value)
		m.printerDetail = clean(e.Detail)
		message = fmt.Sprintf("Printer status changed | printer_name=%q | previous=%s | current=%s", e.PrinterName, previous, s.Printer)
		if m.printerDetail != "" {
			message += " | " + m.printerDetail
		}
		if s.Printer == "unknown" || s.Printer == "access_denied" || s.Printer == "not_installed" || s.Printer == "offline" || s.Printer == "paper_out" || s.Printer == "paper_jam" || s.Printer == "paused" || s.Printer == "error" || s.Printer == "not_configured" {
			level = "warn"
		}
	case domain.PairingChanged:
		s.Pairing = clean(e.Value)
		if e.Value != "checking" {
			message = "Pairing status changed"
		}
	case domain.PairingChecked:
		changed := !s.PairingKnown || s.PairingStale || s.PairedBrowsers != e.BrowserCount
		s.Pairing = "unpaired"
		if e.BrowserCount > 0 {
			s.Pairing = "paired"
		}
		s.PairedBrowsers, s.PairingCheckedAt = e.BrowserCount, e.CheckedAt
		s.PairingKnown, s.PairingStale = true, false
		if changed {
			message = fmt.Sprintf("Browser pairing checked | status=%s | browser_count=%d | checked_at=%s", s.Pairing, e.BrowserCount, e.CheckedAt.Format(time.RFC3339))
		}
	case domain.PairingCheckFailed:
		s.Pairing, s.PairingStale = "error", true
		level, message = "warn", clean(e.Value)
		if message == "" {
			message = "Pairing check failed"
		}
	}
	if message != "" {
		summary := message
		if e.JobID != "" {
			message += " | job_id=" + e.JobID
		}
		entry := m.add(level, message, e.At, false)
		entry.Message = m.Redact(summary)
		m.state.Activity = boundedAppend(m.state.Activity, entry, ActivityLimit)
	}
	m.notify()
}

func (m *Monitor) Log(level, message string) Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.add(level, message, time.Now().UTC(), true)
	m.notify()
	return e
}

func (m *Monitor) Detail(level, message string) Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.add(level, message, time.Now().UTC(), false)
	m.notify()
	return e
}
func (m *Monitor) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.state
	s.Stats.Pending = uint64(max(0, m.pending))
	s.Stats.Processing = uint64(max(0, m.processing))
	s.Logs = append([]Entry(nil), s.Logs...)
	s.Activity = append([]Entry(nil), s.Activity...)
	return s
}
func (m *Monitor) DropLog() { m.mu.Lock(); defer m.mu.Unlock(); m.state.DroppedLogs++; m.notify() }

func (m *Monitor) SetPrinterSettings(settings domain.PrinterSettings, saved bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.PrinterSettings.PrinterName != settings.PrinterName {
		m.printerDetail = ""
		m.printerObserved = false
		m.state.Printer = "unknown"
	}
	if settings.PrinterName == "" {
		m.state.Printer = "not_configured"
	}
	m.state.PrinterSettings = settings
	m.state.PrinterSettingsSaved = saved
	m.notify()
}

var credentialField = regexp.MustCompile(`(?i)["']?(password|passwd|username|access_token|refresh_token|authorization|api[_-]?key|token|pairing_code)["']?\s*[:=]\s*(?:(?:bearer|basic)\s+[^\s,;|]+|"[^"]*"|'[^']*'|[^\s,;|]+)`)

func (m *Monitor) redactFull(message string) string {
	for _, secret := range m.secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[REDACTED]")
		}
	}
	message = credentialField.ReplaceAllString(message, "$1=[REDACTED]")
	return clean(message)
}

func (m *Monitor) Redact(message string) string {
	message = m.redactFull(message)
	if len(message) > 2048 {
		message = string([]rune(message)[:min(len([]rune(message)), 1024)]) + "…"
	}
	return message
}
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
func SafeBroker(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "invalid broker URL"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return clean(u.String())
}
