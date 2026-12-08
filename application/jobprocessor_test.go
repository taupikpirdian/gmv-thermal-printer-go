package application

import (
	"encoding/json"
	"errors"
	"fmt"
	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"sync"
	"sync/atomic"
	"testing"
)

type mockInvoicePrinter struct {
	calls   atomic.Int32
	active  atomic.Int32
	max     atomic.Int32
	outcome domain.PrintOutcome
}

type errorStore struct {
	JobStore
	failStatus domain.JobStatus
}

func (s errorStore) SetStatus(id string, status domain.JobStatus, message string) error {
	if status == s.failStatus {
		return errors.New("simulated disk failure")
	}
	return s.JobStore.SetStatus(id, status, message)
}

type panicPrinter struct{}

func (panicPrinter) Print(domain.Payload) domain.PrintOutcome { panic("printer failure") }

func TestPersistenceFailureBeforeSubmissionNeverPrints(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	printer := &mockInvoicePrinter{}
	p := NewJobProcessor(errorStore{JobStore: s, failStatus: domain.JobProcessing}, printer, s.DeviceID(), false)
	if err := p.Accept(command(s.DeviceID(), "one"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ProcessNext(); err == nil {
		t.Fatal("persistence failure ignored")
	}
	if printer.calls.Load() != 0 {
		t.Fatal("untracked printing occurred")
	}
}

func TestPersistenceFailureAfterSubmissionRecoversUncertain(t *testing.T) {
	dir := t.TempDir()
	s, err := localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	printer := &mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}
	p := NewJobProcessor(errorStore{JobStore: s, failStatus: domain.JobSubmitted}, printer, s.DeviceID(), false)
	if err := p.Accept(command(s.DeviceID(), "one"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ProcessNext(); err == nil {
		t.Fatal("terminal persistence failure ignored")
	}
	s.Close()
	s, err = localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Records()[0].Status != domain.JobUncertain || len(s.Pending()) != 0 || printer.calls.Load() != 1 {
		t.Fatal("unsafe recovery after submission")
	}
}

func TestPrinterPanicPersistsUncertain(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := NewJobProcessor(s, panicPrinter{}, s.DeviceID(), false)
	if err := p.Accept(command(s.DeviceID(), "one"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ProcessNext(); err != nil {
		t.Fatal(err)
	}
	if s.Records()[0].Status != domain.JobUncertain {
		t.Fatal("panic was not recorded as uncertain")
	}
}

func TestFullQueueRejectsWithoutStoppingAgent(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := NewJobProcessor(s, &mockInvoicePrinter{}, s.DeviceID(), false)
	for i := 0; i < 100; i++ {
		if err := p.Accept(command(s.DeviceID(), fmt.Sprint(i)), false); err != nil {
			t.Fatal(err)
		}
	}
	err = p.Accept(command(s.DeviceID(), "overflow"), false)
	var invalid *InvalidCommand
	if !errors.As(err, &invalid) {
		t.Fatalf("queue overflow should be a permanent rejection: %v", err)
	}
	if len(s.Pending()) != 100 {
		t.Fatal("queue overflow corrupted pending jobs")
	}
}

func (p *mockInvoicePrinter) Print(domain.Payload) domain.PrintOutcome {
	n := p.active.Add(1)
	if n > p.max.Load() {
		p.max.Store(n)
	}
	defer p.active.Add(-1)
	p.calls.Add(1)
	return p.outcome
}
func command(device, id string) []byte {
	return []byte(fmt.Sprintf(`{"job_id":%q,"device_id":%q,"action":"print","payload":{"merchant_name":"GMV","no_order":"INV-1","detail_order":[{"amount":12,"total":120,"rate":"10"}]}}`, id, device))
}
func TestJobValidation(t *testing.T) {
	valid := command("device-a", "one")
	cases := []struct {
		name             string
		raw              []byte
		retained, legacy bool
		ok               bool
	}{
		{"valid", valid, false, false, true},
		{"cross-device", command("device-b", "one"), false, true, false},
		{"retained", valid, true, true, false},
		{"bad action", []byte(`{"job_id":"x","device_id":"device-a","action":"exec"}`), false, true, false},
		{"reference only", []byte(`{"job_id":"x","device_id":"device-a","action":"print","invoice_id":"INV-1"}`), false, true, false},
		{"invalid amount", []byte(`{"merchant_name":"GMV","no_order":"1","detail_order":[{"amount":"12","total":12}]}`), false, true, false},
		{"legacy disabled", []byte(`{"merchant_name":"GMV","no_order":"1"}`), false, false, false},
		{"legacy enabled", []byte(`{"merchant_name":"GMV","no_order":"1"}`), false, true, true},
		{"malformed", []byte(`{`), false, true, false},
		{"printer control bytes", []byte(`{"merchant_name":"\u001b@","no_order":"1"}`), false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodePrintJob(tc.raw, "device-a", tc.legacy, tc.retained)
			if (err == nil) != tc.ok {
				t.Fatalf("err=%v", err)
			}
		})
	}
	a, _ := DecodePrintJob([]byte(`{"merchant_name":"GMV","no_order":"1"}`), "device-a", true, false)
	b, _ := DecodePrintJob([]byte(`{ "no_order":"1", "merchant_name":"GMV" }`), "device-a", true, false)
	if a.JobID != b.JobID {
		t.Fatal("legacy dedup key is formatting dependent")
	}
}
func TestSerialProcessingAndPersistentDuplicate(t *testing.T) {
	dir := t.TempDir()
	s, err := localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	device := s.DeviceID()
	printer := &mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted, Message: "spooled"}}
	p := NewJobProcessor(s, printer, device, true)
	for i := 0; i < 10; i++ {
		if err := p.Accept(command(device, fmt.Sprint(i)), false); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Accept(command(device, "0"), false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.ProcessNext(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if printer.calls.Load() != 10 || printer.max.Load() != 1 {
		t.Fatalf("calls=%d parallel=%d", printer.calls.Load(), printer.max.Load())
	}
	s.Close()
	s, err = localstate.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p = NewJobProcessor(s, printer, device, true)
	if err := p.Accept(command(device, "0"), false); err != nil {
		t.Fatal(err)
	}
	if processed, err := p.ProcessNext(); err != nil || processed {
		t.Fatalf("duplicate reprinted: %t %v", processed, err)
	}
	if printer.calls.Load() != 10 {
		t.Fatal("printed duplicate")
	}
}
func TestWrongDeviceAndRetainedNeverPrint(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	printer := &mockInvoicePrinter{}
	p := NewJobProcessor(s, printer, s.DeviceID(), true)
	for _, test := range []struct {
		raw      []byte
		retained bool
	}{{command("other", "x"), false}, {command(s.DeviceID(), "x"), true}} {
		if err := p.Accept(test.raw, test.retained); err == nil {
			t.Fatal("invalid command accepted")
		}
	}
	p.ProcessNext()
	if printer.calls.Load() != 0 {
		t.Fatal("invalid command printed")
	}
}
func TestOutcomesAndPrinterPanic(t *testing.T) {
	for _, status := range []domain.JobStatus{domain.JobSubmitted, domain.JobFailed, domain.JobUncertain, domain.JobSuccess} {
		t.Run(string(status), func(t *testing.T) {
			s, err := localstate.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p := NewJobProcessor(s, &mockInvoicePrinter{outcome: domain.PrintOutcome{Status: status}}, s.DeviceID(), false)
			if err := p.Accept(command(s.DeviceID(), "one"), false); err != nil {
				t.Fatal(err)
			}
			if _, err := p.ProcessNext(); err != nil {
				t.Fatal(err)
			}
			if s.Records()[0].Status != status {
				t.Fatal("wrong terminal status")
			}
			acks := s.Acks()
			if len(acks) != 3 {
				b, _ := json.Marshal(acks)
				t.Fatalf("acks: %s", b)
			}
		})
	}
}
