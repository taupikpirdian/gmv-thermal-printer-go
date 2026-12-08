package pairing

import (
	"context"
	"errors"
	"time"

	"other/go-printer-termal/domain"
)

type BrowserPairings struct {
	BrowserCount int
	CheckedAt    time.Time
}

type BrowserBackend interface {
	Lookup(context.Context, string) (BrowserPairings, error)
}

// LookupError carries scheduling metadata without exposing response bodies or credentials.
type LookupError struct {
	Status     int
	RetryAfter time.Duration
}

func (e *LookupError) Error() string { return "pairing API request failed" }

type BrowserPoller struct {
	DeviceID string
	Backend  BrowserBackend
	Observer domain.RuntimeObserver
}

func (p *BrowserPoller) Check(ctx context.Context) (delay time.Duration, stop bool) {
	delay = 30 * time.Second
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	result, err := p.Backend.Lookup(requestCtx, p.DeviceID)
	if ctx.Err() != nil {
		return delay, true
	}
	if err != nil {
		reason := "Pairing check failed; retrying"
		var failure *LookupError
		if errors.As(err, &failure) {
			switch failure.Status {
			case 401, 403:
				stop = true
				reason = "Pairing authorization failed; check PRINTER_AGENT_API_KEY and restart agent"
			case 429:
				delay = max(delay, failure.RetryAfter)
				reason = "Pairing check rate limited; retry scheduled"
			}
		}
		domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.PairingCheckFailed, Value: reason})
		return delay, stop
	}
	domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.PairingChecked, BrowserCount: result.BrowserCount, CheckedAt: result.CheckedAt})
	return delay, false
}

func (p *BrowserPoller) Run(ctx context.Context) error {
	if p.Backend == nil {
		<-ctx.Done()
		return nil
	}
	for ctx.Err() == nil {
		delay, stop := p.Check(ctx)
		if stop {
			<-ctx.Done()
			return nil
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
	return nil
}
