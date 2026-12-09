// Package pairingapi reads browser pairing counts from the website API.
package pairingapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"other/go-printer-termal/application/pairing"
)

type Client struct {
	baseURL, apiKey string
	http            *http.Client
}

// ValidateConfig allows plain HTTP only on loopback for local development.
func ValidateConfig(baseURL, apiKey string) error {
	if baseURL == "" && apiKey == "" {
		return nil
	}
	if baseURL == "" || apiKey == "" {
		return errors.New("WEB_URL and PRINTER_AGENT_API_KEY must be configured together")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return errors.New("WEB_URL must be a valid base URL without credentials, query or fragment")
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return errors.New("WEB_URL must use HTTPS (HTTP is allowed only for loopback development)")
	}
	if strings.ContainsAny(apiKey, " \t\r\n") {
		return errors.New("PRINTER_AGENT_API_KEY must not contain whitespace")
	}
	return nil
}

func New(baseURL, apiKey string, httpClient *http.Client) (*Client, error) {
	if err := ValidateConfig(baseURL, apiKey); err != nil {
		return nil, err
	}
	if baseURL == "" {
		return nil, errors.New("pairing API configuration is required")
	}
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	// Copy rather than mutate a shared client. Never forward credentials on redirects.
	client := *httpClient
	client.Timeout = 10 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: &client}, nil
}

func (c *Client) Lookup(ctx context.Context, deviceID string) (pairing.BrowserPairings, error) {
	var result pairing.BrowserPairings
	endpoint := c.baseURL + "/api/v1/printer/agents/" + url.PathEscape(deviceID) + "/browser-pairings"
	failure := func(reason string, status int) error {
		return &pairing.LookupError{Endpoint: endpoint, Status: status, Reason: reason}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return result, failure("cannot create request", 0)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return result, failure(connectionFailureReason(err), 0)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		failure := &pairing.LookupError{Status: response.StatusCode, Endpoint: endpoint, Reason: http.StatusText(response.StatusCode)}
		if response.StatusCode == http.StatusTooManyRequests {
			value := response.Header.Get("Retry-After")
			if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds >= 0 {
				failure.RetryAfter = time.Duration(seconds) * time.Second
			} else if date, err := http.ParseTime(value); err == nil {
				failure.RetryAfter = max(0, time.Until(date))
			}
		}
		return result, failure
	}
	// Bound dependency output before decoding; a malformed response must not become zero.
	data, err := io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
	if err != nil {
		return result, failure("response body read failed", response.StatusCode)
	}
	if len(data) > 64*1024 {
		return result, failure("response exceeds 64 KiB", response.StatusCode)
	}
	var body struct {
		DeviceID     string    `json:"device_id"`
		BrowserCount *int      `json:"browser_count"`
		CheckedAt    time.Time `json:"checked_at"`
	}
	if json.Unmarshal(data, &body) != nil {
		return result, failure("invalid JSON or field types (expected device_id, browser_count, checked_at)", response.StatusCode)
	}
	if body.DeviceID != deviceID {
		return result, failure("response device_id mismatch", response.StatusCode)
	}
	if body.BrowserCount == nil {
		return result, failure("response browser_count missing or null", response.StatusCode)
	}
	if *body.BrowserCount < 0 {
		return result, failure("response browser_count is negative", response.StatusCode)
	}
	if body.CheckedAt.IsZero() {
		return result, failure("response checked_at missing or zero", response.StatusCode)
	}
	return pairing.BrowserPairings{BrowserCount: *body.BrowserCount, CheckedAt: body.CheckedAt}, nil
}

// Classify transport errors without logging raw errors, which can contain URLs or credentials.
func connectionFailureReason(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var invalidCert x509.CertificateInvalidError
	var hostname x509.HostnameError
	var network net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "request timeout"
	case errors.Is(err, context.Canceled):
		return "request canceled"
	case errors.As(err, &dns):
		return "DNS resolution failed"
	case errors.As(err, &cert), errors.As(err, &unknownAuthority), errors.As(err, &invalidCert), errors.As(err, &hostname):
		return "TLS certificate verification failed"
	case errors.As(err, &network) && network.Timeout():
		return "network timeout"
	default:
		return "connection failed (check server address, network, and TLS)"
	}
}
