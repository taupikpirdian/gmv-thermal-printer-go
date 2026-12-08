package pairing

import (
	"context"
	"errors"
	"sync"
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
	DeviceID    string
	Backend     BrowserBackend
	Observer    domain.RuntimeObserver
	refreshOnce sync.Once
	refresh     chan struct{}
	retryUntil  time.Time // Owned by the polling loop; preserves server rate limits.
}

func (p *BrowserPoller) refreshRequests() <-chan struct{} {
	p.refreshOnce.Do(func() { p.refresh = make(chan struct{}, 1) })
	return p.refresh
}

// Refresh schedules one check without blocking the UI or overlapping HTTP requests.
func (p *BrowserPoller) Refresh() {
	if p.Backend == nil {
		return
	}
	domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.PairingChanged, Value: "checking"})
	p.refreshRequests()
	select {
	case p.refresh <- struct{}{}:
	default:
	}
}

func (p *BrowserPoller) Check(ctx context.Context) (delay time.Duration, stop bool) {
	domain.Observe(p.Observer, domain.RuntimeEvent{Kind: domain.PairingChanged, Value: "checking"})
	delay = 30 * time.Second
	p.retryUntil = time.Time{}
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
				reason = "Pairing authorization failed; check PRINTER_AGENT_API_KEY; use Reconnect to retry or restart after configuration changes"
			case 429:
				delay = max(delay, failure.RetryAfter)
				p.retryUntil = time.Now().Add(delay)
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
		if !p.waitForCheck(ctx, delay, stop) {
			return nil
		}
	}
	return nil
}

func (p *BrowserPoller) waitForCheck(ctx context.Context, delay time.Duration, stop bool) bool {
	var ticks <-chan time.Time
	if !stop {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		ticks = timer.C
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-ticks:
			return true
		case <-p.refreshRequests():
			if !time.Now().Before(p.retryUntil) {
				return true
			}
		}
	}
}
