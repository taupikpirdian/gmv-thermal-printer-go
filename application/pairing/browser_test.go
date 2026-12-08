package pairing

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/monitor"
)

type lookupFunc func(context.Context, string) (BrowserPairings, error)

func TestRefreshImmediatelyShowsCheckingUntilResponse(t *testing.T) {
	m := monitor.New(monitor.Info{}, 0, nil)
	checked := time.Now().UTC()
	m.Emit(domain.RuntimeEvent{Kind: domain.PairingChecked, BrowserCount: 3, CheckedAt: checked})
	p := BrowserPoller{Observer: m, Backend: lookupFunc(func(context.Context, string) (BrowserPairings, error) {
		if s := m.Snapshot(); s.Pairing != "checking" || s.PairedBrowsers != 3 || !s.PairingCheckedAt.Equal(checked) {
			t.Fatal("in-flight check lost checking label or previous count")
		}
		return BrowserPairings{BrowserCount: 0, CheckedAt: checked.Add(time.Second)}, nil
	})}
	p.Refresh()
	if s := m.Snapshot(); s.Pairing != "checking" || s.PairedBrowsers != 3 {
		t.Fatal("Reconnect did not immediately show checking")
	}
	p.Check(context.Background())
	if s := m.Snapshot(); s.Pairing != "unpaired" || s.PairedBrowsers != 0 {
		t.Fatal("response did not replace checking label")
	}
}

func TestRefreshWithoutBackendKeepsPairingUnavailable(t *testing.T) {
	m := monitor.New(monitor.Info{}, 0, nil)
	p := BrowserPoller{Observer: m}
	p.Refresh()
	if s := m.Snapshot(); s.Pairing != "unavailable" {
		t.Fatal("unconfigured pairing stuck checking")
	}
}

func TestManualRefreshRechecksAfterNormalPollAndAuthFailure(t *testing.T) {
	for _, authFailure := range []bool{false, true} {
		t.Run(fmt.Sprint(authFailure), func(t *testing.T) {
			calls := make(chan struct{}, 4)
			p := BrowserPoller{Backend: lookupFunc(func(context.Context, string) (BrowserPairings, error) {
				calls <- struct{}{}
				if authFailure {
					return BrowserPairings{}, &LookupError{Status: 401}
				}
				return BrowserPairings{CheckedAt: time.Now()}, nil
			})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- p.Run(ctx) }()
			wait := func() {
				t.Helper()
				select {
				case <-calls:
				case <-time.After(time.Second):
					t.Fatal("pairing check was not triggered")
				}
			}
			wait()
			p.Refresh()
			wait()
			cancel()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("refresh poller did not stop")
			}
		})
	}
}

func TestManualRefreshPreservesRateLimit(t *testing.T) {
	p := BrowserPoller{retryUntil: time.Now().Add(time.Minute), Backend: lookupFunc(func(context.Context, string) (BrowserPairings, error) { return BrowserPairings{}, nil })}
	p.Refresh()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if p.waitForCheck(ctx, time.Minute, false) {
		t.Fatal("manual refresh bypassed Retry-After")
	}
}

func (f lookupFunc) Lookup(ctx context.Context, id string) (BrowserPairings, error) {
	return f(ctx, id)
}

func TestBrowserPollingRetainsCountOnFailureAndRecovers(t *testing.T) {
	m := monitor.New(monitor.Info{}, 0, nil)
	calls := 0
	checked := time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	p := BrowserPoller{DeviceID: "device-a", Observer: m, Backend: lookupFunc(func(ctx context.Context, id string) (BrowserPairings, error) {
		calls++
		if id != "device-a" {
			t.Fatal("wrong device")
		}
		switch calls {
		case 1:
			return BrowserPairings{BrowserCount: 3, CheckedAt: checked}, nil
		case 2:
			return BrowserPairings{}, errors.New("private upstream error")
		default:
			return BrowserPairings{BrowserCount: 0, CheckedAt: checked.Add(time.Minute)}, nil
		}
	})}
	if delay, stop := p.Check(context.Background()); delay != 30*time.Second || stop {
		t.Fatal("unexpected normal poll schedule")
	}
	if s := m.Snapshot(); s.Pairing != "paired" || !s.PairingKnown || s.PairedBrowsers != 3 || !s.PairingCheckedAt.Equal(checked) {
		t.Fatalf("paired state: %+v", s)
	}
	p.Check(context.Background())
	if s := m.Snapshot(); s.Pairing != "error" || !s.PairingStale || s.PairedBrowsers != 3 || !s.PairingCheckedAt.Equal(checked) {
		t.Fatal("failure lost last successful pairing result")
	}
	for _, e := range m.Snapshot().Logs {
		if e.Message == "private upstream error" {
			t.Fatal("upstream error leaked")
		}
	}
	p.Check(context.Background())
	if s := m.Snapshot(); s.Pairing != "unpaired" || s.PairingStale || s.PairedBrowsers != 0 {
		t.Fatal("recovery did not update pairing")
	}
}

func TestBrowserPollingHonorsAuthAndRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		status int
		delay  time.Duration
		stop   bool
	}{{401, 30 * time.Second, true}, {403, 30 * time.Second, true}, {429, 90 * time.Second, false}, {503, 30 * time.Second, false}} {
		p := BrowserPoller{Backend: lookupFunc(func(context.Context, string) (BrowserPairings, error) {
			return BrowserPairings{}, &LookupError{Status: tc.status, RetryAfter: 90 * time.Second}
		})}
		delay, stop := p.Check(context.Background())
		if delay != tc.delay || stop != tc.stop {
			t.Fatalf("status %d: delay %v, stop %v", tc.status, delay, stop)
		}
	}
}

func TestBrowserPollerChecksImmediatelyAndWaitsForShutdownAfterAuthFailure(t *testing.T) {
	entered := make(chan struct{}, 1)
	p := BrowserPoller{Backend: lookupFunc(func(ctx context.Context, _ string) (BrowserPairings, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("request lacks timeout")
		}
		entered <- struct{}{}
		return BrowserPairings{}, &LookupError{Status: 401}
	})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("no immediate lookup")
	}
	select {
	case <-done:
		t.Fatal("auth failure must not terminate other agent services")
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("poller ignored shutdown")
	}
}

func TestPairingFailureBeforeFirstResponseKeepsCountUnknown(t *testing.T) {
	m := monitor.New(monitor.Info{PairingStatus: "checking"}, 0, nil)
	m.Emit(domain.RuntimeEvent{Kind: domain.PairingCheckFailed})
	if s := m.Snapshot(); s.PairingKnown || s.Pairing != "error" {
		t.Fatal("failed lookup inferred zero paired browsers")
	}
}
