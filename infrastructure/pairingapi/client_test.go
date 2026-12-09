package pairingapi

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"other/go-printer-termal/application/pairing"
	"other/go-printer-termal/internal/monitor"
	"strings"
	"testing"
)

func TestLookupUsesDevicePathAndBearerToken(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/printer/agents/device-a/browser-pairings" || r.Header.Get("Authorization") != "Bearer private-key" || r.Header.Get("Accept") != "application/json" {
			t.Error("incorrect pairing request")
		}
		fmt.Fprint(w, `{"device_id":"device-a","browser_count":3,"checked_at":"2026-12-08T14:00:00Z"}`)
	}))
	defer server.Close()
	client, err := New(server.URL+"/", "private-key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Lookup(context.Background(), "device-a")
	if err != nil || result.BrowserCount != 3 || result.CheckedAt.IsZero() {
		t.Fatalf("lookup: %+v, %v", result, err)
	}
}

func TestLookupRejectsInvalidResponses(t *testing.T) {
	for _, body := range []string{
		`{"device_id":"other","browser_count":0,"checked_at":"2026-12-08T14:00:00Z"}`,
		`{"device_id":"device-a","checked_at":"2026-12-08T14:00:00Z"}`,
		`{"device_id":"device-a","browser_count":-1,"checked_at":"2026-12-08T14:00:00Z"}`,
		`{"device_id":"device-a","browser_count":1.5,"checked_at":"2026-12-08T14:00:00Z"}`,
		`{"device_id":"device-a","browser_count":0,"checked_at":"invalid"}`,
		`{"device_id":"device-a","browser_count":0,"checked_at":null}`,
		`{"device_id":"device-a","browser_count":0,"checked_at":"2026-12-08T14:00:00Z"} {}`,
	} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
			defer server.Close()
			client, err := New(server.URL, "private-key", server.Client())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.Lookup(context.Background(), "device-a"); err == nil {
				t.Fatal("accepted invalid pairing response")
			}
		})
	}
}

func TestLookupDoesNotFollowRedirectsOrExposeServerErrors(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Location", "/redirect")
				w.Header().Set("Retry-After", "90")
				w.WriteHeader(status)
				fmt.Fprint(w, "private-key backend internals")
			}))
			defer server.Close()
			client, err := New(server.URL, "private-key", server.Client())
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Lookup(context.Background(), "device-a")
			if err == nil || strings.Contains(err.Error(), "private-key") || strings.Contains(err.Error(), "backend internals") || calls != 1 {
				t.Fatalf("unsafe error/redirect handling: %v, calls=%d", err, calls)
			}
		})
	}
}

func TestPairingFailureDiagnosticsReachLogs(t *testing.T) {
	for _, tc := range []struct {
		name                string
		status              int
		body, reason, retry string
	}{
		{"server", 503, "private-key backend internals", "Service Unavailable", "retry_in=30s"},
		{"auth", 401, "private-key", "Unauthorized", "automatic_retry=false"},
		{"rate limit", 429, "private-key", "Too Many Requests", "retry_in=1m30s"},
		{"html response", 200, "<html>private-key</html>", "invalid JSON or field types", "retry_in=30s"},
		{"missing count", 200, `{"device_id":"device-a","checked_at":"2026-12-08T14:00:00Z"}`, "browser_count missing", "retry_in=30s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "90")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client, err := New(server.URL, "private-key", server.Client())
			if err != nil {
				t.Fatal(err)
			}
			m := monitor.New(monitor.Info{}, 0, nil)
			poller := pairing.BrowserPoller{DeviceID: "device-a", Backend: client, Observer: m}
			poller.Check(context.Background())
			logs := m.Snapshot().Logs
			if len(logs) != 1 {
				t.Fatalf("expected failure log, got %v", logs)
			}
			message := logs[0].Message
			for _, want := range []string{server.URL + "/api/v1/printer/agents/device-a/browser-pairings", fmt.Sprintf("http_status=%d", tc.status), tc.reason, tc.retry, "duration=", "device_id=device-a"} {
				if !strings.Contains(message, want) {
					t.Errorf("missing %q in %s", want, message)
				}
			}
			for _, secret := range []string{"private-key", "backend internals", "<html>"} {
				if strings.Contains(message, secret) {
					t.Errorf("unsafe log: %s", message)
				}
			}
		})
	}
}

func TestConnectionFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "request timeout"},
		{context.Canceled, "request canceled"},
		{&net.DNSError{Err: "private-key", Name: "private-key"}, "DNS resolution failed"},
		{x509.UnknownAuthorityError{}, "TLS certificate verification failed"},
		{errors.New("private-key"), "connection failed (check server address, network, and TLS)"},
	} {
		wrapped := fmt.Errorf("request: %w", tc.err)
		if got := connectionFailureReason(wrapped); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
