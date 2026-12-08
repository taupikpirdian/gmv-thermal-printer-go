package domain

import (
	"errors"
	"time"
)

var ErrQueueFull = errors.New("local queue is full")

type JobStatus string

const (
	JobReceived   JobStatus = "received"
	JobProcessing JobStatus = "processing"
	JobSubmitted  JobStatus = "submitted"
	JobSuccess    JobStatus = "success"
	JobFailed     JobStatus = "failed"
	JobDuplicate  JobStatus = "duplicate"
	JobUncertain  JobStatus = "uncertain"
)

type PrintJob struct {
	JobID     string  `json:"job_id"`
	DeviceID  string  `json:"device_id"`
	InvoiceID string  `json:"invoice_id,omitempty"`
	Action    string  `json:"action"`
	CreatedAt string  `json:"created_at,omitempty"`
	Payload   Payload `json:"payload"`
	Legacy    bool    `json:"legacy,omitempty"`
}

type JobRecord struct {
	Job        PrintJob  `json:"job"`
	Status     JobStatus `json:"status"`
	Message    string    `json:"message"`
	ReceivedAt time.Time `json:"received_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Acknowledgement struct {
	EventID   string    `json:"event_id"`
	JobID     string    `json:"job_id"`
	DeviceID  string    `json:"device_id"`
	Status    JobStatus `json:"status"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// PrintOutcome distinguishes spool submission from verified physical printing.
type PrintOutcome struct {
	Status  JobStatus
	Message string
}
