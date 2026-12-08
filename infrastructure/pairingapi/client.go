// Package pairingapi reads browser pairing counts from the website API.
package pairingapi

import (
	"context"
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/printer/agents/"+url.PathEscape(deviceID)+"/browser-pairings", nil)
	if err != nil {
		return result, errors.New("cannot create pairing API request")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return result, errors.New("pairing API connection failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		failure := &pairing.LookupError{Status: response.StatusCode}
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
	if err != nil || len(data) > 64*1024 {
		return result, errors.New("invalid pairing API response")
	}
	var body struct {
		DeviceID     string    `json:"device_id"`
		BrowserCount *int      `json:"browser_count"`
		CheckedAt    time.Time `json:"checked_at"`
	}
	if json.Unmarshal(data, &body) != nil || body.DeviceID != deviceID || body.BrowserCount == nil || *body.BrowserCount < 0 || body.CheckedAt.IsZero() {
		return result, errors.New("invalid pairing API response")
	}
	return pairing.BrowserPairings{BrowserCount: *body.BrowserCount, CheckedAt: body.CheckedAt}, nil
}
