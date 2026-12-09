package application

import (
	"context"
	"errors"
	"log"
	"other/go-printer-termal/domain"
	"sync"
	"time"
)

type JobStore interface {
	Accept(domain.PrintJob) (domain.JobRecord, bool, error)
	Pending() []domain.JobRecord
	SetStatus(string, domain.JobStatus, string) error
	Reject(string, string) error
}

type InvoicePrinter interface {
	Print(domain.Payload) domain.PrintOutcome
}

type JobProcessor struct {
	store       JobStore
	printer     InvoicePrinter
	device      string
	allowLegacy bool
	processMu   sync.Mutex
	wake        chan struct{}
	observer    domain.RuntimeObserver
}

func NewJobProcessor(s JobStore, p InvoicePrinter, device string, allowLegacy bool) *JobProcessor {
	return &JobProcessor{store: s, printer: p, device: device, allowLegacy: allowLegacy, wake: make(chan struct{}, 1)}
}

// SetObserver must be called before starting the worker/subscriber.
func (p *JobProcessor) SetObserver(observer domain.RuntimeObserver) { p.observer = observer }

// Accept persists admission before the MQTT delivery can be acknowledged.
func (p *JobProcessor) Accept(raw []byte, retained bool) error {
	domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.CommandReceived, Value: string(raw)})
	job, err := DecodePrintJob(raw, p.device, p.allowLegacy, retained)
	if err != nil {
		if job.DeviceID == p.device && safeID(job.JobID) {
			if storageErr := p.store.Reject(job.JobID, err.Error()); storageErr != nil {
				return storageErr
			}
		}
		domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.CommandRejected})
		return err
	}
	_, duplicate, err := p.store.Accept(job)
	if err != nil {
		if errors.Is(err, domain.ErrQueueFull) {
			if persistErr := p.store.Reject(job.JobID, "Local print queue is full; backend must retry later with the same job_id"); persistErr != nil {
				return persistErr
			}
			domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.CommandRejected})
			return &InvalidCommand{Reason: "Local print queue is full"}
		}
		return err
	}
	kind := domain.JobAccepted
	if duplicate {
		kind = domain.JobDuplicated
	}
	domain.Observe(p.observer, domain.RuntimeEvent{Kind: kind, JobID: job.JobID})
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return nil
}

func (p *JobProcessor) ProcessNext() (bool, error) {
	p.processMu.Lock()
	defer p.processMu.Unlock()
	pending := p.store.Pending()
	if len(pending) == 0 {
		return false, nil
	}
	job := pending[0].Job
	if err := p.store.SetStatus(job.JobID, domain.JobProcessing, "Submitting print job"); err != nil {
		return false, err
	}
	domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.JobStarted, JobID: job.JobID})
	result := p.print(job.Payload)
	switch result.Status {
	case domain.JobSubmitted, domain.JobSuccess, domain.JobFailed, domain.JobUncertain:
	default:
		result = domain.PrintOutcome{Status: domain.JobUncertain, Message: "Printer returned an unrecognized outcome; manual reconciliation required"}
	}
	if err := p.store.SetStatus(job.JobID, result.Status, result.Message); err != nil {
		return true, err
	}
	domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.JobFinished, JobID: job.JobID, Status: result.Status})
	if p.observer == nil {
		log.Printf("Print job completed | job_id=%s | status=%s", job.JobID, result.Status)
	}
	return true, nil
}

func (p *JobProcessor) print(payload domain.Payload) (out domain.PrintOutcome) {
	defer func() {
		if recover() != nil {
			out = domain.PrintOutcome{Status: domain.JobUncertain, Message: "Printing interrupted by an internal error; manual reconciliation required"}
		}
	}()
	return p.printer.Print(payload)
}

// A persistence error is fatal to this worker: never continue with uncertain state.
func (p *JobProcessor) Run(ctx context.Context) error {
	// Drain an active local test before service shutdown closes state and logging.
	defer func() { p.processMu.Lock(); p.processMu.Unlock() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		done, err := p.ProcessNext()
		if err != nil {
			return err
		}
		if done {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-p.wake:
		}
	}
}
