package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"other/go-printer-termal/domain"
)

func TestOperationalDashboardHidesTechnicalMetadata(t *testing.T) {
	m, source, _ := testModel()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnected})
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTSubscribed})
	m.Update(changedMsg{})
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"GMV PRINT AGENT", "ONLINE", "Dry Run", "Waiting for print jobs", "Received", "Pending", "Simulated", "Failed", "550e8400…0000"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing cashier-facing field %q", want)
		}
	}
	for _, technical := range []string{source.Snapshot().Info.DeviceID, source.Snapshot().Info.ClientID, source.Snapshot().Info.BrokerURL, source.Snapshot().Info.Topic, "Reconnect attempts", "Legacy mode", "Duplicate jobs"} {
		if strings.Contains(view, technical) {
			t.Fatalf("technical metadata still on dashboard: %q", technical)
		}
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	details := ansi.Strip(m.View().Content)
	for _, want := range []string{source.Snapshot().Info.DeviceID, "MQTT Client ID", "Broker URL", "Transport protocol", "QoS", "TLS verification", "Reconnect attempts", "Legacy compatibility", "Duplicate jobs"} {
		if !strings.Contains(details, want) {
			t.Fatalf("details missing %q", want)
		}
	}
}

func TestMainPrintStatusReflectsActualPhases(t *testing.T) {
	m, source, _ := testModel()
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnecting})
	m.Update(changedMsg{})
	if got := m.printPresentation().title; got != "Connecting to server..." {
		t.Fatal(got)
	}
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnected})
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTSubscribed})
	source.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted})
	source.Emit(domain.RuntimeEvent{Kind: domain.JobStarted})
	m.Update(changedMsg{})
	if got := m.printPresentation().title; got != "Processing print job..." {
		t.Fatal(got)
	}
	source.Emit(domain.RuntimeEvent{Kind: domain.JobFinished, Status: domain.JobSubmitted})
	m.Update(changedMsg{})
	if got := m.printPresentation().title; got != "Print simulation completed" {
		t.Fatal(got)
	}
	m.now = time.Now().Add(time.Minute)
	if got := m.printPresentation().title; got != "Waiting for print jobs" {
		t.Fatal(got)
	}
	source.Emit(domain.RuntimeEvent{Kind: domain.MQTTDisconnected})
	m.Update(changedMsg{})
	if got := m.printPresentation().title; got != "Connection lost" {
		t.Fatal(got)
	}
}

func TestPhysicalSubmissionIsNeverClaimedAsVerifiedPrinting(t *testing.T) {
	m, _, _ := testModel()
	m.state.Info.DryRun = false
	m.state.MQTT = "connected"
	m.state.Subscription = "active"
	m.state.PrintStatus = domain.JobSubmitted
	m.state.PrintUpdatedAt = time.Now()
	got := m.printPresentation()
	if got.title != "Print job submitted" || !strings.Contains(got.description, "not verified") {
		t.Fatalf("misleading submission result: %+v", got)
	}
	m.state.Stats.Processing = 1
	m.state.PrintPhase = domain.JobSubmitting
	if got := m.printPresentation().title; got != "Sending to printer..." {
		t.Fatal(got)
	}
	m.state.MQTT = "disconnected"
	if got := m.printPresentation().title; got != "Sending to printer..." {
		t.Fatal("connection state hid actual active submission")
	}
}

func TestRecentActivityIsFiveSimpleNewestFirstEntries(t *testing.T) {
	m, source, _ := testModel()
	for _, message := range []string{"Print Agent started · Dry Run; no physical printing", "MQTT connected; awaiting subscription", "Device subscription active (QoS 1)", "Print job received and queued", "Print job processing", "Dry run rendered; no physical printing"} {
		source.Log("info", message)
	}
	m.Update(changedMsg{})
	entries := m.recentActivity()
	if len(entries) != 5 || entries[0].Message != "Print simulation completed" || entries[len(entries)-1].Message != "Connected to GMV server" {
		t.Fatalf("activity not simplified/limited: %+v", entries)
	}
}

func TestNormalDashboardIsCompactAndContainsAllPanels(t *testing.T) {
	m, _, _ := testModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	view := ansi.Strip(m.View().Content)
	for _, title := range []string{"PRINT STATUS", "DEVICE STATUS", "Received", "RECENT ACTIVITY", "Q"} {
		if !strings.Contains(view, title) {
			t.Fatalf("normal terminal hides %q", title)
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	if len(strings.Split(m.View().Content, "\n")) > 38 {
		t.Fatal("dashboard pads large terminal with excessive blank space")
	}
}

func TestFailureRemainsVisibleAndActiveWorkHasPriority(t *testing.T) {
	m, _, _ := testModel()
	m.state.MQTT = "connected"
	m.state.Subscription = "active"
	m.state.PrintStatus = domain.JobFailed
	m.state.PrintUpdatedAt = time.Now().Add(-time.Hour)
	if m.printPresentation().title != "Printing failed" {
		t.Fatal("failure disappeared without another job")
	}
	m.state.Stats.Processing = 1
	m.state.PrintPhase = domain.JobStarted
	if m.printPresentation().title != "Processing print job..." {
		t.Fatal("old failure hid current work")
	}
}

func TestPanelsAlignAndDashboardDoesNotWrapIdentifiers(t *testing.T) {
	m, _, _ := testModel()
	for _, width := range []int{37, 47, 61} {
		device := m.devicePanel(width)
		main := m.mainPanel(width, lipgloss.Height(device))
		if lipgloss.Height(device) != lipgloss.Height(main) || lipgloss.Width(device) != width || lipgloss.Width(main) != width {
			t.Fatalf("uneven panel dimensions at %d: device %dx%d, main %dx%d", width, lipgloss.Width(device), lipgloss.Height(device), lipgloss.Width(main), lipgloss.Height(main))
		}
		if !strings.Contains(ansi.Strip(device), shortID(m.state.Info.DeviceID)) {
			t.Fatal("short device identity wrapped or disappeared")
		}
	}
}

func TestNarrowTerminalsKeepConnectionAndQuitVisible(t *testing.T) {
	for _, width := range []int{20, 36, 37} {
		m, source, _ := testModel()
		source.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnecting})
		m.Update(changedMsg{})
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "RECONNECTING") || !strings.Contains(view, "Q Quit") {
			t.Fatalf("narrow terminal hides state/control at %d", width)
		}
	}
}

func TestVersionPrefixIsNotDuplicated(t *testing.T) {
	m, _, _ := testModel()
	m.state.Info.Version = "v1.0.0"
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := ansi.Strip(m.View().Content)
	if strings.Contains(view, "vv1.0.0") || !strings.Contains(view, "v1.0.0") {
		t.Fatal("environment version rendered incorrectly")
	}
}
