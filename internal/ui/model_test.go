package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/monitor"
)

type testControls struct{ reconnects, shutdowns int }

func (c *testControls) Reconnect() { c.reconnects++ }
func (c *testControls) Shutdown()  { c.shutdowns++ }
func testModel() (*Model, *monitor.Monitor, *testControls) {
	source := monitor.New(monitor.Info{DeviceName: "TEST-KASIR", DeviceID: "550e8400-e29b-41d4-a716-446655440000", ClientID: "gmv-printer-550e8400-e29b-41d4-a716-446655440000", Version: "1.0.0", BrokerURL: "wss://mqtt.example.com:443/mqtt", Topic: "gmv/printer/550e8400-e29b-41d4-a716-446655440000/print", PrinterStatus: "unknown", PairingStatus: "unavailable", DryRun: true, Legacy: true}, 0, nil)
	controls := &testControls{}
	return New(context.Background(), source, controls, make(chan struct{})), source, controls
}
func TestResponsiveDashboardFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 8}, {40, 15}, {80, 24}, {120, 40}, {160, 45}} {
		m, _, _ := testModel()
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := m.View().Content
		if lines := strings.Split(view, "\n"); len(lines) > size[1] {
			t.Fatalf("height overflow at %v: %d", size, len(lines))
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > size[0] {
				t.Fatalf("width overflow at %v: %q", size, line)
			}
		}
		if !strings.Contains(ansi.Strip(view), "Q") {
			t.Fatal("shutdown shortcut disappeared")
		}
	}
}
func TestDashboardShowsActualStatusesAndExplicitDryRun(t *testing.T) {
	m, source, _ := testModel()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnected})
	m.Update(changedMsg{})
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"GMV PRINT AGENT", "Garuda Multi Valasindo", "Dry Run", "unknown", "loading...", "unavailable", "Received", "Simulated"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q", want)
		}
	}
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTSubscribed})
	m.Update(changedMsg{})
	if !strings.Contains(ansi.Strip(m.View().Content), "active") {
		t.Fatal("subscription not updated")
	}
}
func TestShortcutsDoNotQuitBeforeServicesStop(t *testing.T) {
	m, _, controls := testModel()
	m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	if controls.reconnects != 1 {
		t.Fatal("reconnect not forwarded")
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.page != detailsPage {
		t.Fatal("details navigation failed")
	}
	m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.page != logsPage {
		t.Fatal("logs navigation failed")
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if controls.shutdowns != 1 || cmd != nil {
		t.Fatal("Q exited before graceful service completion")
	}
	_, cmd = m.Update(stoppedMsg{})
	if cmd == nil {
		t.Fatal("services finished but UI did not exit")
	}
}
func TestInteractiveDetectionRejectsRedirectedStreams(t *testing.T) {
	if Interactive(nil, nil) {
		t.Fatal("nil streams considered interactive")
	}
	output, err := os.Create(filepath.Join(t.TempDir(), "redirected-output"))
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	if Interactive(os.Stdin, output) {
		t.Fatal("redirected output considered interactive")
	}
	t.Setenv("TERM", "dumb")
	if Interactive(os.Stdin, os.Stdout) {
		t.Fatal("dumb terminal considered interactive")
	}
}
