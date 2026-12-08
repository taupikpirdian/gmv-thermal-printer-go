package pairingapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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
