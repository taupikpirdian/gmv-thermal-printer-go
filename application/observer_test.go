package application

import (
	"testing"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"other/go-printer-termal/internal/monitor"
)

func TestProcessorReportsRealDurableTransitions(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := monitor.New(monitor.Info{DryRun: true}, 0, nil)
	p := NewJobProcessor(s, &mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}, s.DeviceID(), false)
	p.SetObserver(m)
	raw := command(s.DeviceID(), "observed")
	if err := p.Accept(raw, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Snapshot().Stats; got.Received != 1 || got.Pending != 1 {
		t.Fatalf("admission: %+v", got)
	}
	if _, err := p.ProcessNext(); err != nil {
		t.Fatal(err)
	}
	if err := p.Accept(raw, false); err != nil {
		t.Fatal(err)
	}
	got := m.Snapshot().Stats
	if got.Pending != 0 || got.Processed != 1 || got.Simulated != 1 || got.Duplicate != 1 || got.Verified != 0 {
		t.Fatalf("outcomes: %+v", got)
	}
}
