package spooler

import "other/go-printer-termal/domain"

type PrinterSettingsSource interface{ Current() domain.PrinterSettings }
type ManagedPrinter struct {
	Settings     PrinterSettingsSource
	DryRun       bool
	Observer     domain.RuntimeObserver
	StatusSource interface{ Status() string }
}

func (p ManagedPrinter) Print(payload domain.Payload) domain.PrintOutcome {
	// Read once per job: rendering and submission must use the same profile.
	settings := p.Settings.Current()
	return (Printer{Name: settings.PrinterName, PaperWidth: settings.PaperWidth, DryRun: p.DryRun, Observer: p.Observer}).Print(payload)
}
func (p ManagedPrinter) Status() string {
	if p.StatusSource != nil {
		return p.StatusSource.Status()
	}
	return "unknown"
}
