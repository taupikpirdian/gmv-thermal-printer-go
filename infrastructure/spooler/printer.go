package spooler

import (
	"bytes"
	"other/go-printer-termal/application"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/escpos"
)

type Printer struct {
	Name       string
	PaperWidth int
	DryRun     bool
	Observer   domain.RuntimeObserver
}

// Render preserves the existing invoice layout and ESC/POS encoding.
func Render(payload domain.Payload, width int) ([]byte, error) {
	var buf bytes.Buffer
	engine := escpos.NewEscposPrinter(&buf)
	if err := (application.PrintInvoiceUseCase{PaperWidth: width}).Execute(engine, payload); err != nil {
		return nil, err
	}
	engine.Cut()
	if err := engine.PrintAndFlush(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func (p Printer) Print(payload domain.Payload) domain.PrintOutcome {
	data, err := Render(payload, p.PaperWidth)
	if err != nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Invoice rendering failed before printer submission"}
	}
	if p.DryRun {
		return domain.PrintOutcome{Status: domain.JobSubmitted, Message: "DRY RUN: invoice rendered; no data sent to a physical printer"}
	}
	domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.JobSubmitting})
	return submit(p.Name, data)
}

// Spool acceptance cannot verify physical readiness or successful paper output.
func (p Printer) Status() string { return "unknown" }
