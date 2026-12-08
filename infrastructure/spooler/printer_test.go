package spooler

import (
	"bytes"
	"other/go-printer-termal/domain"
	"testing"
)

type observedEvents struct{ events []domain.RuntimeEvent }

func (o *observedEvents) Emit(event domain.RuntimeEvent) { o.events = append(o.events, event) }

func TestDryRunDoesNotAnnouncePhysicalSubmission(t *testing.T) {
	observer := &observedEvents{}
	p := Printer{Name: "DO-NOT-OPEN", PaperWidth: 42, DryRun: true, Observer: observer}
	result := p.Print(domain.Payload{MerchantName: "GMV", NoOrder: "TEST"})
	if result.Status != domain.JobSubmitted {
		t.Fatal("dry-run outcome changed")
	}
	for _, event := range observer.events {
		if event.Kind == domain.JobSubmitting {
			t.Fatal("dry-run announced physical printer activity")
		}
	}
}

func TestDryRunRendersExistingInvoiceWithoutSpooler(t *testing.T) {
	invoice := domain.Payload{MerchantName: "GMV", NoOrder: "INV-123", DetailOrder: []domain.DetailOrder{{Currency: "USD", Amount: float64(10), Total: float64(150000), Rate: "15000"}}, Header: domain.Header{Title: "INVOICE PEMBELIAN"}}
	data, err := Render(invoice, 42)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GMV", "INV-123", "INVOICE PEMBELIAN", "150.000", "Authorized Money Changer"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatalf("invoice missing %q", want)
		}
	}
	if !bytes.HasSuffix(data, []byte{0x1d, 0x56, 0x01}) {
		t.Fatal("cut command lost")
	}
	p := Printer{Name: "DO-NOT-OPEN", PaperWidth: 42, DryRun: true}
	if out := p.Print(invoice); out.Status != domain.JobSubmitted {
		t.Fatalf("dry run: %+v", out)
	}
	if p.Status() != "unknown" {
		t.Fatal("unverified printer reported ready")
	}
}
