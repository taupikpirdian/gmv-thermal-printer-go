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
	if err := profile.ValidateInitial(); err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	engine := escpos.NewEscposPrinter(&buffer)
	engine.AppendRaw("\x1b@")
	line := func(text string) { domain.PrintLeftAlignedText(engine, profile.PaperWidth, text) }
	separator := func() {
		engine.AlignLeft()
		line(domain.RepeatRune('-', profile.PaperWidth))
	}
	engine.AlignCenter()
	engine.BoldOn()
	line("GARUDA MULTI VALASINDO")
	line("PRINTER TEST")
	engine.BoldOff()
	separator()
	for _, text := range []string{
		"Printer : " + profile.PrinterName,
		"Date    : " + at.Format("02 Jan 2006"),
		"Time    : " + at.Format("15:04:05 MST (UTC-07:00)"),
		"Source  : GMV Print Agent",
		fmt.Sprintf("Width   : %d columns", profile.PaperWidth),
	} {
		line(text)
	}
	separator()
	engine.BoldOn()
	line("CHARACTER TEST")
	engine.BoldOff()
	line("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	line("abcdefghijklmnopqrstuvwxyz")
	line("0123456789 !@#$%&*+-/()")
	engine.NewLine()
	line("Normal text")
	engine.BoldOn()
	line("Bold text")
	engine.BoldOff()
	separator()
	engine.AlignLeft()
	line("LEFT")
	engine.AlignCenter()
	line("CENTER")
	engine.AlignRight()
	line("RIGHT")
	separator()
	engine.AlignCenter()
	engine.BoldOn()
	line("END OF TEST PRINT")
	engine.BoldOff()
	line("BUKAN BUKTI TRANSAKSI")
	line("GMV Printing Service")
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
