package ui

import (
	tea "charm.land/bubbletea/v2"
	"other/go-printer-termal/internal/desktop"
	"testing"
)

func TestDesktopQuitHidesWithoutStoppingServices(t *testing.T) {
	for _, inSettings := range []bool{false, true} {
		m, source, controls := testModel()
		hidden := 0
		m.hideWindow = func() { hidden++ }
		if inSettings {
			m.page = printerSettingsPage
			m.printerForm.saving = true
		}
		m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		if hidden != 1 || controls.shutdowns != 0 || m.stopping || source.Snapshot().Stopping || m.quitAfterSave {
			t.Fatal("hiding changed the service lifecycle")
		}
		if !inSettings {
			m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
			m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
			if hidden != 2 || controls.reconnects != 1 {
				t.Fatal("window did not preserve controls after hiding")
			}
		}
	}
}

func TestNativeKeysMatchExistingDashboardCommands(t *testing.T) {
	for _, tc := range []struct {
		event desktop.Event
		want  string
	}{
		{desktop.Event{Text: "P"}, "P"}, {desktop.Event{Key: "ctrl+s"}, "ctrl+s"}, {desktop.Event{Key: "shift+tab"}, "shift+tab"}, {desktop.Event{Key: "up"}, "up"}, {desktop.Event{Key: "esc"}, "esc"}, {desktop.Event{Text: "雪"}, "雪"},
	} {
		if got := desktopKey(tc.event).(tea.KeyPressMsg).String(); got != tc.want {
			t.Fatalf("%+v: %s", tc.event, got)
		}
	}
}
