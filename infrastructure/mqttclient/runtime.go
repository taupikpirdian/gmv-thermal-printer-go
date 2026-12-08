package mqttclient

import (
	"strings"
	"sync"

	"other/go-printer-termal/domain"
)

// connectionEvents serializes observations for one connection generation. Paho
// may deliver loss callbacks after the session owner has already finished.
type connectionEvents struct {
	mu           sync.Mutex
	observer     domain.RuntimeObserver
	lost, closed bool
}

func (e *connectionEvents) update(kind domain.RuntimeKind, apply func()) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.lost {
		return false
	}
	if kind == domain.MQTTDisconnected {
		e.lost = true
	}
	if apply != nil {
		apply()
	}
	domain.Observe(e.observer, domain.RuntimeEvent{Kind: kind})
	return true
}
func (e *connectionEvents) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	if !e.lost {
		domain.Observe(e.observer, domain.RuntimeEvent{Kind: domain.MQTTDisconnected})
	}
	e.closed = true
}

// Paho wraps some transport failures as text instead of preserving error chains.
// Classify locally and never forward the raw string (URLs may contain secrets).
func failureReason(err error) string {
	if err == nil {
		return "Connection ended"
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "certificate"), strings.Contains(text, "tls:"), strings.Contains(text, "x509:"):
		return "TLS certificate or handshake failure"
	case strings.Contains(text, "authoriz"), strings.Contains(text, "authoris"), strings.Contains(text, "user name or password"):
		return "MQTT authentication or authorization rejected"
	case strings.Contains(text, "subscription"), strings.Contains(text, "suback"):
		return "QoS 1 device subscription rejected"
	case strings.Contains(text, "no such host"), strings.Contains(text, "lookup "):
		return "Broker DNS lookup failed"
	case strings.Contains(text, "timeout"), strings.Contains(text, "timed out"):
		return "MQTT connection or operation timed out"
	case strings.Contains(text, "manual reconnect"):
		return "Manual reconnect requested"
	default:
		return "Network connection unavailable or closed"
	}
}
