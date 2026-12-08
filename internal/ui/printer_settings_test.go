package ui

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"github.com/charmbracelet/x/ansi"
	"other/go-printer-termal/domain"
	"strings"
	"testing"
)

type printerControls struct {
	testControls
	profile domain.PrinterSettings
	saves   int
	fail    bool
}

func (c *printerControls) PrinterSettings() domain.PrinterSettings { return c.profile }
func (c *printerControls) SavePrinterSettings(profile domain.PrinterSettings) error {
	c.saves++
	if c.fail {
		return errors.New("disk unavailable")
	}
	c.profile = profile
	return nil
}
func settingsModel() (*Model, *printerControls) {
	m, _, _ := testModel()
	c := &printerControls{profile: domain.PrinterSettings{PrinterName: "EPSON TM-U220 Receipt", PaperWidth: 42, Offsite: 8}}
	m.controls = c
	m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	return m, c
}
func editValue(m *Model, value string) {
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Update(tea.PasteMsg{Content: value})
}

func TestPrinterSettingsFormEditsAndSavesWithoutDashboardShortcuts(t *testing.T) {
	m, c := settingsModel()
	if m.page != printerSettingsPage {
		t.Fatal("P did not open settings")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if c.shutdowns != 0 {
		t.Fatal("editing printer name triggered Quit")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editValue(m, "48")
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editValue(m, "0")
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd == nil || c.saves != 0 {
		t.Fatal("save was not deferred to a command")
	}
	m.Update(cmd())
	if c.profile != (domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 48, Offsite: 0}) || c.saves != 1 {
		t.Fatal("edited settings not saved")
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "Saved locally") {
		t.Fatal("save confirmation missing")
	}
}
func TestSettingsCancelAndValidationDoNotChangeActiveProfile(t *testing.T) {
	m, c := settingsModel()
	original := c.profile
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.page != dashboardPage || c.profile != original || c.saves != 0 {
		t.Fatal("Esc did not discard changes")
	}
	m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	editValue(m, "-1")
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || c.saves != 0 {
		t.Fatal("invalid width reached persistence")
	}
}
func TestFailedSettingsSaveDoesNotShowSuccess(t *testing.T) {
	m, c := settingsModel()
	c.fail = true
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("missing save command")
	}
	m.Update(cmd())
	view := ansi.Strip(m.View().Content)
	if strings.Contains(view, "Saved locally") || !strings.Contains(view, "Could not save") {
		t.Fatal("failed write was misreported")
	}
}

func TestUncertainSaveIsNotReportedAsRollbackOrSuccess(t *testing.T) {
	m, _ := settingsModel()
	m.Update(printerSavedMsg{err: domain.ErrCommitUncertain})
	if !m.printerForm.warning || m.printerForm.failed || !strings.Contains(m.printerForm.message, "unconfirmed") {
		t.Fatal("uncertain disk commit misreported")
	}
}
func TestQuitDuringSaveWaitsForSaveResult(t *testing.T) {
	m, c := settingsModel()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if c.shutdowns != 0 {
		t.Fatal("quit abandoned a pending settings save")
	}
	m.Update(cmd())
	if c.shutdowns != 1 {
		t.Fatal("quit did not resume after save")
	}
}
func TestShortSettingsViewKeepsFocusedFieldVisible(t *testing.T) {
	m, _ := settingsModel()
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 15})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if !strings.Contains(ansi.Strip(m.View().Content), "OFFSITE") {
		t.Fatal("focused settings field is hidden on a short terminal")
	}
}

func TestPrinterDropdownListsOnlySupportedNamesAndRejectsFreeText(t *testing.T) {
	m, _ := settingsModel()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	view := ansi.Strip(m.View().Content)
	for _, name := range []string{"EPSON TM-U220 Receipt", "TM-U220IIB"} {
		if !strings.Contains(view, name) {
			t.Fatalf("dropdown missing %q", name)
		}
	}
	m.Update(tea.PasteMsg{Content: "Unsupported printer"})
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.printerForm.values[0] != "EPSON TM-U220 Receipt" {
		t.Fatal("printer name allowed free text")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.page != printerSettingsPage || m.printerForm.values[0] != "EPSON TM-U220 Receipt" {
		t.Fatal("Esc should close dropdown without selecting or leaving settings")
	}
}

func TestPrinterDropdownPreservesSavedSelectionAndRequiresSupportedChoice(t *testing.T) {
	m, c := settingsModel()
	c.profile.PrinterName = "TM-U220IIB"
	m.openPrinterSettings()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.printerForm.values[0] != "TM-U220IIB" {
		t.Fatal("saved selection changed on opening dropdown")
	}
	c.profile.PrinterName = "Legacy printer"
	m.openPrinterSettings()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || c.saves != 0 || !m.printerForm.failed {
		t.Fatal("unsupported printer should require explicit selection before saving")
	}
}

func TestPrinterDropdownKeepsSelectionVisibleOnShortTerminal(t *testing.T) {
	m, _ := settingsModel()
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 15})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if !strings.Contains(ansi.Strip(m.View().Content), "TM-U220IIB") {
		t.Fatal("highlighted printer option hidden on short terminal")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.printerForm.active != 1 || m.printerForm.printerOpen || m.printerForm.values[0] != "TM-U220IIB" {
		t.Fatal("Tab did not commit the highlighted choice and advance to paper width")
	}
}

func TestDashboardShowsPrinterNameAndKeepsTuningInDetails(t *testing.T) {
	m, source, _ := testModel()
	source.SetPrinterSettings(domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: 48, Offsite: 8}, true)
	m.Update(changedMsg{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	dashboard := ansi.Strip(m.View().Content)
	if !strings.Contains(dashboard, "Printer name: TM-U220IIB") {
		t.Fatal("selected printer is missing from Device Status")
	}
	if strings.Contains(dashboard, "Paper width") || strings.Contains(dashboard, "OFFSITE") {
		t.Fatal("printer tuning leaked into main dashboard")
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	details := ansi.Strip(m.View().Content)
	for _, want := range []string{"Paper width (characters): 48", "OFFSITE (stored only): 8"} {
		if !strings.Contains(details, want) {
			t.Fatalf("details missing %q", want)
		}
	}
}
