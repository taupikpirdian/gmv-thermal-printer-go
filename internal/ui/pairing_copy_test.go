package ui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"other/go-printer-termal/application/pairing"
	"other/go-printer-termal/internal/monitor"
)

func TestCopyPairingDataUsesFullIdentityAndOnlySafeFields(t *testing.T) {
	m, _, _ := testModel()
	info := m.state.Info
	info.Hostname = "KASIR-01"
	info.DeviceName = "Kasir Jakarta 日本"
	source := monitor.New(info, 0, nil)
	m.source = source
	m.state = source.Snapshot()
	var copied string
	m.copyClipboard = func(ctx context.Context, data string) error { copied = data; return nil }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if cmd == nil || copied != "" {
		t.Fatal("copy blocked Update or was not started")
	}
	m.Update(cmd())
	var got pairing.CodeRequest
	if err := json.Unmarshal([]byte(copied), &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceID != m.state.Info.DeviceID || got.DeviceName != m.state.Info.DeviceName || got.Hostname != "KASIR-01" || got.AppVersion != m.state.Info.Version {
		t.Fatal("copied identity is incomplete/abbreviated")
	}
	var fields map[string]any
	json.Unmarshal([]byte(copied), &fields)
	if len(fields) != 4 {
		t.Fatal("pairing export contains extra data")
	}
	for _, key := range []string{"password", "username", "broker_url", "topic", "pairing_code", "printer_name", "payload"} {
		if _, ok := fields[key]; ok {
			t.Fatal("unsafe or nonexistent pairing data exported")
		}
	}
	if m.state.Pairing != "unavailable" || !strings.Contains(m.copyNotice, "Copied") {
		t.Fatal("copy changed pairing or failed to confirm native copy")
	}
}
func TestTerminalFallbackDoesNotClaimClipboardConfirmation(t *testing.T) {
	m, _, _ := testModel()
	m.copyClipboard = func(context.Context, string) error { return errors.New("native clipboard unavailable") }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	_, fallback := m.Update(cmd())
	if fallback == nil || !strings.Contains(m.copyNotice, "verify") || strings.Contains(m.copyNotice, "Copied") {
		t.Fatal("OSC52 fallback was falsely confirmed")
	}
}
func TestPrinterNameEditingDoesNotCopyPairingData(t *testing.T) {
	m, _ := settingsModel()
	calls := 0
	m.copyClipboard = func(context.Context, string) error { calls++; return nil }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if cmd != nil || calls != 0 {
		t.Fatal("C shortcut intercepted printer-name editing")
	}
}
func TestCopyShortcutFitsNarrowDashboard(t *testing.T) {
	for _, width := range []int{20, 36, 60, 80, 120} {
		m, _, _ := testModel()
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "C") || !strings.Contains(view, "Q") {
			t.Fatalf("copy/quit shortcut hidden at width %d", width)
		}
	}
}
