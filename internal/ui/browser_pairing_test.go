package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"other/go-printer-termal/domain"
)

func TestBrowserPairingCountAndStaleResultInDashboardAndDetails(t *testing.T) {
	m, source, _ := testModel()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	checked := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	source.Emit(domain.RuntimeEvent{Kind: domain.PairingChecked, BrowserCount: 3, CheckedAt: checked})
	m.Update(changedMsg{})
	if got := ansi.Strip(m.devicePanel(60)); !strings.Contains(got, "Paired browsers: 3") || !strings.Contains(got, "Device pairing: paired") {
		t.Fatalf("pairing result missing: %s", got)
	}
	source.Emit(domain.RuntimeEvent{Kind: domain.PairingCheckFailed})
	m.Update(changedMsg{})
	if got := ansi.Strip(m.devicePanel(60)); !strings.Contains(got, "3 (stale)") || !strings.Contains(got, "error") {
		t.Fatalf("stale count missing: %s", got)
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	details := ansi.Strip(m.View().Content)
	if !strings.Contains(details, "2026-12-08T14:00:00Z") || !strings.Contains(details, "3 (stale)") {
		t.Fatal("details lost last pairing check")
	}
}

func TestBrowserCountUnknownBeforeSuccessfulCheck(t *testing.T) {
	m, _, _ := testModel()
	got := ansi.Strip(m.devicePanel(60))
	if !strings.Contains(got, "Paired browsers: unknown") {
		t.Fatal("unknown browser count displayed as zero")
	}
}
