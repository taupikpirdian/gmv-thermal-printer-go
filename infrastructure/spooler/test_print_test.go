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
	data, err := RenderTestPage(profile, time.Date(2026, 12, 9, 10, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GMV TEST PRINT", "EPSON TM-U220 Receipt", "2026-12-09 10:30:00", "42", "0123456789", "NOT A TRANSACTION"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing %q", want)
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
