package spooler

import (
	"bytes"
	"other/go-printer-termal/domain"
	"strings"
	"testing"
	"time"
)

func TestTestPageRendersSelectedProfileAndCut(t *testing.T) {
	profile := domain.PrinterSettings{PrinterName: "EPSON TM-U220 Receipt", PaperWidth: 42}
	data, err := RenderTestPage(profile, time.Date(2026, 12, 9, 7, 23, 32, 0, time.FixedZone("WIB", 7*60*60)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GARUDA MULTI VALASINDO", "PRINTER TEST", "EPSON TM-U220 Receipt", "09 Dec 2026", "07:23:32 WIB", "GMV Print Agent", "42", "CHARACTER TEST", "0123456789 !@#$%&*+-/()", "Normal text", "Bold text", "END OF TEST PRINT", "BUKAN BUKTI TRANSAKSI", "GMV Printing Service"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing %q", want)
		}
	}
	for _, want := range []string{"\x1ba\x00LEFT\n", "\x1ba\x01CENTER\n", "\x1ba\x02RIGHT\n", "\x1bE\x01Bold text\n\x1bE\x00"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing formatting/alignment: %q", want)
		}
	}
	if !bytes.HasSuffix(data, []byte{0x1d, 0x56, 1}) {
		t.Fatal("missing cut")
	}
	p := ManagedPrinter{DryRun: true}
	// Use a valid profile with a nonexistent queue; dry run must never open it.
	p.Settings = testProfile{domain.PrinterSettings{PrinterName: "DO-NOT-OPEN", PaperWidth: 42}}
	out := p.TestPrint()
	if out.Status != domain.JobSubmitted || !strings.Contains(out.Message, "DRY RUN") {
		t.Fatalf("dry run: %+v", out)
	}
}

type testProfile struct{ profile domain.PrinterSettings }

func (s testProfile) Current() domain.PrinterSettings { return s.profile }

func TestTestPageWrapsToSelectedPaperWidth(t *testing.T) {
	for _, width := range []int{10, 24, 42, 48} {
		profile := domain.PrinterSettings{PrinterName: "TM-U220IIB", PaperWidth: width}
		data, err := RenderTestPage(profile, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		// Remove the ESC/POS commands used by this text-only test page.
		text := string(data)
		for _, command := range []string{"\x1b@", "\x1ba\x00", "\x1ba\x01", "\x1ba\x02", "\x1bE\x00", "\x1bE\x01", "\x1dV\x01"} {
			text = strings.ReplaceAll(text, command, "")
		}
		for _, line := range strings.Split(text, "\n") {
			if len([]rune(line)) > width {
				t.Errorf("width %d overflow: %q", width, line)
			}
		}
	}
}

func TestDryRunTestPrintWithoutConfiguredQueue(t *testing.T) {
	// Blank selection still needs the normal paper settings for rendering.
	p := ManagedPrinter{Settings: staticTestSettings{domain.PrinterSettings{PaperWidth: 42}}, DryRun: true}
	if out := p.TestPrint(); out.Status != domain.JobSubmitted {
		t.Fatal(out)
	}
}

type staticTestSettings struct{ profile domain.PrinterSettings }

func (s staticTestSettings) Current() domain.PrinterSettings { return s.profile }
