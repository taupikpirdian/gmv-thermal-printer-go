package application

import (
	"context"
	"other/go-printer-termal/domain"
)

// TestPrint shares the invoice worker's lock; local diagnostics never enter the
// persistent invoice queue or generate backend acknowledgements.
func (p *JobProcessor) TestPrint(ctx context.Context) (out domain.PrintOutcome) {
	p.processMu.Lock()
	defer p.processMu.Unlock()
	if ctx.Err() != nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Agent is stopping"}
	}
	printer, ok := p.printer.(interface{ TestPrint() domain.PrintOutcome })
	if !ok {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Test print is unavailable"}
	}
	domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.TestPrintStarted})
	defer func() {
		if recover() != nil {
			out = domain.PrintOutcome{Status: domain.JobUncertain, Message: "Test print interrupted; check the printer before retrying"}
		}
		switch out.Status {
		case domain.JobSubmitted, domain.JobSuccess, domain.JobFailed, domain.JobUncertain:
		default:
			out = domain.PrintOutcome{Status: domain.JobUncertain, Message: "Unknown test print outcome; check the printer before retrying"}
		}
		domain.Observe(p.observer, domain.RuntimeEvent{Kind: domain.TestPrintFinished, Status: out.Status, Value: out.Message})
	}()
	return printer.TestPrint()
}
