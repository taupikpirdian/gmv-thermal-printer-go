package ui

import (
	tea "charm.land/bubbletea/v2"
	"other/go-printer-termal/domain"
	"strings"
	"testing"
)

type testPrintControls struct {
	printerControls
	tests   int
	outcome domain.PrintOutcome
}

func (c *testPrintControls) TestPrint() domain.PrintOutcome { c.tests++; return c.outcome }

func TestTestPrintShortcutIsAsyncAndSuppressesDuplicateRequests(t *testing.T) {
	m, _, _ := testModel()
	c := &testPrintControls{outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}
	m.controls = c
	m.state.Info.DryRun = false
	_, cmd := m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	if cmd == nil || c.tests != 0 {
		t.Fatal("test print must run outside UI loop")
	}
	_, duplicate := m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	if duplicate != nil {
		t.Fatal("duplicate test print scheduled")
	}
	m.Update(cmd())
	if c.tests != 1 || !strings.Contains(m.testPrintNotice, "spooler") {
		t.Fatal("test result missing")
	}
}

func TestPrinterTestRequiresSavedProfileAndDistinguishesDryRun(t *testing.T) {
	m, _, _ := testModel()
	c := &testPrintControls{printerControls: printerControls{profile: domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 42}}, outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}
	m.controls = c
	m.openPrinterSettings()
	m.printerForm.values[1] = "48"
	_, cmd := m.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if cmd != nil || !strings.Contains(m.printerForm.message, "Save") {
		t.Fatal("unsaved settings allowed test on wrong profile")
	}
	m.printerForm.values[1] = "42"
	m.state.Info.DryRun = true
	_, cmd = m.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("missing saved profile test")
	}
	m.Update(cmd())
	if !strings.Contains(m.testPrintNotice, "Dry run") {
		t.Fatal("simulation misreported as physical print")
	}
}
