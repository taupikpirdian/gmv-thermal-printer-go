package spooler

import (
	"bytes"
	"fmt"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/escpos"
	"time"
)

// RenderTestPage exercises the selected width and ESC/POS text formatting.
func RenderTestPage(profile domain.PrinterSettings, at time.Time) ([]byte, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	engine := escpos.NewEscposPrinter(&buffer)
	engine.AppendRaw("\x1b@")
	engine.AlignCenter()
	engine.BoldOn()
	engine.AppendRaw("GMV TEST PRINT\n")
	engine.BoldOff()
	engine.AlignLeft()
	for _, line := range []string{
		"Printer: " + profile.PrinterName,
		"Time: " + at.Format("2006-01-02 15:04:05 MST"),
		fmt.Sprintf("Paper width: %d columns", profile.PaperWidth),
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ",
		"abcdefghijklmnopqrstuvwxyz",
		"0123456789 .,:;!?+-*/()",
	} {
		domain.PrintLeftAlignedText(engine, profile.PaperWidth, line)
	}
	engine.AppendRaw(domain.RepeatRune('-', profile.PaperWidth) + "\n")
	engine.BoldOn()
	domain.PrintLeftAlignedText(engine, profile.PaperWidth, "Bold text / Teks tebal")
	engine.BoldOff()
	domain.PrintLeftAlignedText(engine, profile.PaperWidth, "NOT A TRANSACTION")
	engine.NewLines(2)
	engine.Cut()
	if err := engine.PrintAndFlush(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (p ManagedPrinter) TestPrint() domain.PrintOutcome {
	profile := p.Settings.Current()
	data, err := RenderTestPage(profile, time.Now())
	if err != nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Test page rendering failed; check printer settings"}
	}
	if p.DryRun {
		return domain.PrintOutcome{Status: domain.JobSubmitted, Message: "DRY RUN: test page rendered; no data sent to a physical printer"}
	}
	return submit(profile.PrinterName, data)
}
