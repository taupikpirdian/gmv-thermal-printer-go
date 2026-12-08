package application

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"other/go-printer-termal/domain"
	"reflect"
	"strings"
	"time"
	"unicode"
)

const MaxPrintPayload = 1024 * 1024

// InvalidCommand is permanent; acknowledging it must not trigger printer work.
type InvalidCommand struct{ Reason string }

func (e *InvalidCommand) Error() string { return e.Reason }

func DecodePrintJob(raw []byte, device string, allowLegacy, retained bool) (domain.PrintJob, error) {
	var job domain.PrintJob
	invalid := func(message string) (domain.PrintJob, error) { return job, &InvalidCommand{message} }
	if len(raw) == 0 || len(raw) > MaxPrintPayload {
		return invalid("Print payload is empty or exceeds 1 MiB")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return invalid("Invalid JSON object")
	}
	// Decode routing metadata separately to support both nested and flat invoices.
	type metadata struct {
		JobID     string `json:"job_id"`
		DeviceID  string `json:"device_id"`
		InvoiceID string `json:"invoice_id"`
		Action    string `json:"action"`
		CreatedAt string `json:"created_at"`
	}
	var m metadata
	if err := json.Unmarshal(raw, &m); err != nil {
		return invalid("Invalid job metadata types")
	}
	job = domain.PrintJob{JobID: m.JobID, DeviceID: m.DeviceID, InvoiceID: m.InvoiceID, Action: m.Action, CreatedAt: m.CreatedAt}
	if retained {
		return invalid("Retained print commands are forbidden")
	}
	_, hasJob := fields["job_id"]
	_, hasDevice := fields["device_id"]
	_, hasAction := fields["action"]
	legacy := !hasJob && !hasDevice && !hasAction
	if legacy {
		if !allowLegacy {
			return invalid("Legacy commands are disabled; job_id, device_id and action are required")
		}
		canonical, err := json.Marshal(fields)
		if err != nil {
			return invalid("Invalid legacy payload")
		}
		// Marshal the decoded object so whitespace in nested values is immaterial.
		var value any
		if err := json.Unmarshal(canonical, &value); err != nil {
			return invalid("Invalid legacy payload")
		}
		canonical, _ = json.Marshal(value)
		job.JobID = fmt.Sprintf("legacy-%x", sha256.Sum256(canonical))
		job.DeviceID = device
		job.Action = "print"
		job.Legacy = true
	} else {
		if job.DeviceID != device {
			return invalid("Command targets another device")
		}
		if !safeID(job.JobID) || job.Action != "print" {
			return invalid("job_id is required (max 128 safe characters) and action must be print")
		}
	}
	if len(job.InvoiceID) > 128 {
		return invalid("invoice_id exceeds 128 characters")
	}
	if job.CreatedAt != "" {
		if _, err := time.Parse(time.RFC3339, job.CreatedAt); err != nil {
			return invalid("created_at must use RFC3339")
		}
	}
	invoice := raw
	if nested, ok := fields["payload"]; ok {
		invoice = nested
	}
	if err := json.Unmarshal(invoice, &job.Payload); err != nil {
		return invalid("Invalid invoice field types")
	}
	if strings.TrimSpace(job.Payload.MerchantName) == "" || strings.TrimSpace(job.Payload.NoOrder) == "" {
		return invalid("Full invoice payload with merchant_name and no_order is required; invoice fetching is not configured")
	}
	if len(job.Payload.DetailOrder) > 1000 {
		return invalid("Too many invoice detail rows")
	}
	for _, d := range job.Payload.DetailOrder {
		for _, v := range []any{d.Amount, d.Total} {
			n, ok := v.(float64)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n >= float64(math.MaxInt64) {
				return invalid("Detail amount and total must be nonnegative JSON numbers below int64 maximum")
			}
		}
	}
	if !safeText(reflect.ValueOf(job.Payload)) {
		return invalid("Invoice contains unsupported control characters")
	}
	if logo := job.Payload.Logo; logo != "" {
		u, err := url.Parse(logo)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
			return invalid("Logo must be an HTTP(S) URL without embedded credentials")
		}
	}
	return job, nil
}

func safeID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:", r)) {
			return false
		}
	}
	return true
}
func safeText(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		for _, r := range v.String() {
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
				return false
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !safeText(v.Field(i)) {
				return false
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if !safeText(v.Index(i)) {
				return false
			}
		}
	case reflect.Interface:
		if !v.IsNil() {
			return safeText(v.Elem())
		}
	}
	return true
}
