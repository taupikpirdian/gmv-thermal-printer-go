package application

import (
	"context"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"other/go-printer-termal/internal/monitor"
	"strings"
	"testing"
	"time"
)

type localTestPrinter struct {
	mockInvoicePrinter
	entered, release chan struct{}
}

func (p *localTestPrinter) TestPrint() domain.PrintOutcome {
	p.calls.Add(1)
	if p.entered != nil {
		close(p.entered)
		<-p.release
	}
	return p.outcome
}

func TestLocalTestPrintReportsResultWithoutInvoiceAccounting(t *testing.T) {
	printer := &localTestPrinter{mockInvoicePrinter: mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted, Message: "Submitted to spooler"}}}
	p := NewJobProcessor(nil, printer, "device-a", false)
	m := monitor.New(monitor.Info{}, 0, nil)
	p.SetObserver(m)
	out := p.TestPrint(context.Background())
	if out.Status != domain.JobSubmitted || printer.calls.Load() != 1 {
		t.Fatalf("outcome: %+v", out)
	}
	s := m.Snapshot()
	if s.Stats.Received != 0 || s.Stats.Processed != 0 || s.Stats.Submitted != 0 || len(s.Logs) != 2 || !strings.Contains(s.Logs[1].Message, "Test print") {
		t.Fatalf("incorrect accounting/logs: %+v", s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p.TestPrint(ctx).Status != domain.JobFailed || printer.calls.Load() != 1 {
		t.Fatal("printed after cancellation")
	}
}

func TestShutdownWaitsForActiveTestPrint(t *testing.T) {
	printer := &localTestPrinter{entered: make(chan struct{}), release: make(chan struct{})}
	p := NewJobProcessor(nil, printer, "device-a", false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan domain.PrintOutcome, 1)
	go func() { done <- p.TestPrint(ctx) }()
	select {
	case <-printer.entered:
	case <-time.After(time.Second):
		t.Fatal("test did not start")
	}
	cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- p.Run(ctx) }()
	select {
	case <-stopped:
		t.Fatal("shutdown abandoned test print")
	case <-time.After(20 * time.Millisecond):
	}
	close(printer.release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
	<-done
}

func TestLocalTestPrintSerializesWithInvoiceWorker(t *testing.T) {
	store, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	printer := &localTestPrinter{entered: make(chan struct{}), release: make(chan struct{}), mockInvoicePrinter: mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}}
	p := NewJobProcessor(store, printer, store.DeviceID(), false)
	if err := p.Accept(command(store.DeviceID(), "invoice-one"), false); err != nil {
		t.Fatal(err)
	}
	testDone := make(chan domain.PrintOutcome, 1)
	go func() { testDone <- p.TestPrint(context.Background()) }()
	select {
	case <-printer.entered:
	case <-time.After(time.Second):
		t.Fatal("test print did not start")
	}
	invoiceDone := make(chan error, 1)
	go func() { _, err := p.ProcessNext(); invoiceDone <- err }()
	select {
	case <-invoiceDone:
		t.Fatal("invoice overlapped active test print")
	case <-time.After(20 * time.Millisecond):
	}
	close(printer.release)
	<-testDone
	select {
	case err := <-invoiceDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("invoice stayed blocked")
	}
	if printer.calls.Load() != 2 || len(store.Records()) != 1 || store.Records()[0].Status != domain.JobSubmitted {
		t.Fatal("test print altered invoice persistence")
	}
}
