package ui

import (
	tea "charm.land/bubbletea/v2"
	"other/go-printer-termal/domain"
	"strconv"
	"time"
)

type TestPrintControls interface{ TestPrint() domain.PrintOutcome }
type testPrintedMsg struct{ outcome domain.PrintOutcome }

func (m *Model) startTestPrint() tea.Cmd {
	if m.testPrinting || m.stopping || m.state.Stopping {
		return nil
	}
	controls, ok := m.controls.(TestPrintControls)
	if !ok {
		return nil
	}
	if m.page == printerSettingsPage {
		if m.printerForm.saving {
			return nil
		}
		settings, ok := m.controls.(PrinterSettingsControls)
		if !ok {
			return nil
		}
		profile := settings.PrinterSettings()
		if m.printerForm.values != ([3]string{profile.PrinterName, strconv.Itoa(profile.PaperWidth), strconv.Itoa(profile.Offsite)}) {
			m.printerForm.failed = true
			m.printerForm.message = "Save printer settings before Test Print."
			return nil
		}
	}
	m.testPrinting = true
	m.testPrintNotice = "Preparing test print..."
	return func() tea.Msg { return testPrintedMsg{outcome: controls.TestPrint()} }
}

func (m *Model) testPrintResult(result testPrintedMsg) {
	m.testPrinting = false
	m.testPrintWarning = false
	switch result.outcome.Status {
	case domain.JobSubmitted:
		m.testPrintNotice = "Test print sent to spooler. Check the paper output."
		if m.state.Info.DryRun {
			m.testPrintNotice = "Dry run: test page rendered; no physical printing."
		}
	case domain.JobSuccess:
		m.testPrintNotice = "Test print verified."
	case domain.JobUncertain:
		m.testPrintWarning = true
		m.testPrintNotice = "Test print outcome uncertain. Check the printer before retrying."
	default:
		m.testPrintWarning = true
		m.testPrintNotice = "Test print failed. Open Logs for details."
	}
	m.testPrintUntil = time.Now().Add(15 * time.Second)
	if m.page == printerSettingsPage {
		m.printerForm.failed = m.testPrintWarning
		m.printerForm.warning = false
		m.printerForm.message = m.testPrintNotice
	}
	m.state = m.source.Snapshot()
}
