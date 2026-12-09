package domain

import "time"

// Runtime events carry operational metadata and incoming print commands for detailed logging.
type RuntimeKind string

const (
	MQTTConnecting     RuntimeKind = "mqtt_connecting"
	MQTTConnected      RuntimeKind = "mqtt_connected"
	MQTTSubscribed     RuntimeKind = "mqtt_subscribed"
	MQTTDisconnected   RuntimeKind = "mqtt_disconnected"
	MQTTReconnecting   RuntimeKind = "mqtt_reconnecting"
	HeartbeatSent      RuntimeKind = "heartbeat_sent"
	JobAccepted        RuntimeKind = "job_accepted"
	JobStarted         RuntimeKind = "job_started"
	JobSubmitting      RuntimeKind = "job_submitting"
	JobFinished        RuntimeKind = "job_finished"
	JobDuplicated      RuntimeKind = "job_duplicated"
	CommandReceived    RuntimeKind = "command_received"
	CommandRejected    RuntimeKind = "command_rejected"
	ServiceStopping    RuntimeKind = "service_stopping"
	TestPrintStarted   RuntimeKind = "test_print_started"
	TestPrintFinished  RuntimeKind = "test_print_finished"
	PrinterChanged     RuntimeKind = "printer_changed"
	PairingChanged     RuntimeKind = "pairing_changed"
	PairingChecked     RuntimeKind = "pairing_checked"
	PairingCheckFailed RuntimeKind = "pairing_check_failed"
)

type RuntimeEvent struct {
	Kind         RuntimeKind
	At           time.Time
	Status       JobStatus
	JobID        string
	Value        string
	BrowserCount int
	CheckedAt    time.Time
	PrinterName  string
	Detail       string
}

// RuntimeObserver must update bounded memory only and must not wait for consumers.
type RuntimeObserver interface{ Emit(RuntimeEvent) }

func Observe(observer RuntimeObserver, event RuntimeEvent) {
	if observer != nil {
		observer.Emit(event)
	}
}
