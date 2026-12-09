package monitor

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"other/go-printer-termal/domain"
)

func TestActualConnectionAndSubscriptionAreSeparate(t *testing.T) {
	m := New(Info{DeviceID: "device", PrinterStatus: "unknown", PairingStatus: "unavailable"}, 0, nil)
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnecting})
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnected})
	if s := m.Snapshot(); s.MQTT != "connected" || s.Subscription != "inactive" || s.Overall() == "Online" {
		t.Fatal("connection was mistaken for subscription readiness")
	}
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTSubscribed})
	if s := m.Snapshot(); s.Subscription != "active" || s.Overall() != "Online" {
		t.Fatal("SUBACK did not activate service")
	}
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTDisconnected})
	if s := m.Snapshot(); s.MQTT != "disconnected" || s.Subscription != "inactive" {
		t.Fatal("stale subscription")
	}
}

func TestChangingPrinterDiscardsPreviousStatusAndLateObservations(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.SetPrinterSettings(domain.PrinterSettings{PrinterName: "EPSON TM-U220 Receipt"}, true)
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "EPSON TM-U220 Receipt", Value: "offline"})
	if m.Snapshot().Printer != "offline" {
		t.Fatal("selected printer status not applied")
	}
	m.SetPrinterSettings(domain.PrinterSettings{PrinterName: "TM-U220IIB"}, true)
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "EPSON TM-U220 Receipt", Value: "printing"})
	if m.Snapshot().Printer != "unknown" {
		t.Fatal("previous printer observation applied to new printer")
	}
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "TM-U220IIB", Value: "paper_out"})
	if m.Snapshot().Printer != "paper_out" {
		t.Fatal("new printer status not applied")
	}
}

func TestConcurrentJobCountersAndNonblockingNotifications(t *testing.T) {
	m := New(Info{DryRun: true}, 2, nil)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted})
			m.Emit(domain.RuntimeEvent{Kind: domain.JobStarted})
			m.Emit(domain.RuntimeEvent{Kind: domain.JobFinished, Status: domain.JobSubmitted})
			m.Emit(domain.RuntimeEvent{Kind: domain.JobDuplicated})
		}()
	}
	wg.Wait()
	s := m.Snapshot()
	if s.Stats.Received != 100 || s.Stats.Pending != 2 || s.Stats.Processed != 100 || s.Stats.Duplicate != 100 || s.Stats.Simulated != 100 || s.Stats.Verified != 0 || s.Stats.Submitted != 0 {
		t.Fatalf("incorrect stats: %+v", s.Stats)
	}
	if len(s.Activity) > 8 {
		t.Fatal("unbounded recent activity")
	}
}

func TestLogsAreBoundedRedactedAndDoNotExposeControlSequences(t *testing.T) {
	m := New(Info{}, 0, []string{"top-secret", "private-token"})
	for i := 0; i < 250; i++ {
		m.Log("info", fmt.Sprintf("entry %d password=top-secret access_token=private-token \x1b[31m", i))
	}
	s := m.Snapshot()
	if len(s.Logs) != 200 || len(s.Activity) != 8 {
		t.Fatalf("unbounded entries: %d/%d", len(s.Logs), len(s.Activity))
	}
	for _, entry := range s.Logs {
		if strings.Contains(entry.Message, "top-secret") || strings.Contains(entry.Message, "private-token") || strings.ContainsRune(entry.Message, '\x1b') {
			t.Fatal("secret/control leaked")
		}
	}
	s.Logs[0].Message = "mutated snapshot"
	if m.Snapshot().Logs[0].Message == "mutated snapshot" {
		t.Fatal("snapshot aliases mutable monitor state")
	}
}

func TestHeartbeatsDoNotFloodActivity(t *testing.T) {
	m := New(Info{}, 0, nil)
	now := time.Now().UTC()
	for i := 0; i < 100; i++ {
		m.Emit(domain.RuntimeEvent{Kind: domain.HeartbeatSent, At: now})
	}
	s := m.Snapshot()
	if len(s.Activity) != 0 || !s.LastHeartbeat.Equal(now) {
		t.Fatal("heartbeat handling incorrect")
	}
}

func TestFailuresAndReconnectsReflectRealEvents(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnecting})
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTDisconnected})
	m.Emit(domain.RuntimeEvent{Kind: domain.MQTTConnecting})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobStarted})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobFinished, Status: domain.JobUncertain})
	s := m.Snapshot()
	if s.ReconnectAttempts != 1 || s.Stats.Failed != 1 || s.Stats.Uncertain != 1 || s.Stats.Verified != 0 {
		t.Fatalf("incorrect event counters: %+v", s)
	}
}

func TestAdmissionNotificationCanArriveAfterProcessing(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.Emit(domain.RuntimeEvent{Kind: domain.JobStarted})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobFinished, Status: domain.JobSubmitted})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted})
	if s := m.Snapshot(); s.Stats.Pending != 0 || s.Stats.Processing != 0 {
		t.Fatalf("out-of-order observer events corrupted queue counts: %+v", s.Stats)
	}
}

func TestDetailedMetadataDoesNotCrowdRecentActivity(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.Detail("info", "technical startup metadata")
	m.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted, JobID: "correlation-id"})
	s := m.Snapshot()
	if len(s.Activity) != 1 || strings.Contains(s.Activity[0].Message, "correlation-id") || !strings.Contains(s.Logs[1].Message, "correlation-id") {
		t.Fatal("activity summaries and technical details were not separated")
	}
}

func TestUnknownTokenFormatsAreRedacted(t *testing.T) {
	m := New(Info{}, 0, nil)
	for _, message := range []string{`Authorization: Bearer private-access-token`, `{"access_token":"private-access-token"}`, `username=private-access-token`} {
		if got := m.Redact(message); strings.Contains(got, "private-access-token") {
			t.Fatalf("credential field was not redacted: %q", got)
		}
	}
}

func TestSubmissionObservationOnlyChangesPresentationPhase(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.Emit(domain.RuntimeEvent{Kind: domain.JobAccepted})
	m.Emit(domain.RuntimeEvent{Kind: domain.JobStarted})
	before := m.Snapshot().Stats
	m.Emit(domain.RuntimeEvent{Kind: domain.JobSubmitting})
	state := m.Snapshot()
	if state.PrintPhase != domain.JobSubmitting || state.PrintStatus != domain.JobProcessing || state.Stats != before {
		t.Fatal("submission observation altered processing statistics")
	}
	m.Emit(domain.RuntimeEvent{Kind: domain.JobFinished, Status: domain.JobSubmitted})
	if state := m.Snapshot(); state.PrintStatus != domain.JobSubmitted || state.Stats.Processed != 1 || state.Stats.Verified != 0 {
		t.Fatal("submission was mistaken for physical success")
	}
}

func TestPrinterStatusDoesNotLogChangingDetailsAtEveryPoll(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.SetPrinterSettings(domain.PrinterSettings{PrinterName: "Custom"}, true)
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "printing", Detail: "flags=0x400"})
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "printing", Detail: "flags=0x600"})
	if len(m.Snapshot().Logs) != 1 {
		t.Fatal("same status logged twice")
	}
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "offline"})
	logs := m.Snapshot().Logs
	if len(logs) != 2 || logs[1].Level != "warn" || !strings.Contains(logs[1].Message, "previous=printing") {
		t.Fatal("missing warning transition", logs)
	}
}

func TestPrinterStatusDetailAppearingLaterDoesNotCreateAnotherTransition(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.SetPrinterSettings(domain.PrinterSettings{PrinterName: "Custom"}, true)
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "ready"})
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "ready", Detail: "source=GetPrinterW"})
	if len(m.Snapshot().Logs) != 1 {
		t.Fatal("unchanged status created another transition")
	}
}

func TestLateUnconfiguredObservationCannotOverwriteSelectedQueue(t *testing.T) {
	m := New(Info{}, 0, nil)
	m.SetPrinterSettings(domain.PrinterSettings{PrinterName: "Custom"}, true)
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, PrinterName: "Custom", Value: "ready"})
	m.Emit(domain.RuntimeEvent{Kind: domain.PrinterChanged, Value: "not_configured"})
	if m.Snapshot().Printer != "ready" {
		t.Fatal("late empty-queue observation replaced selected queue status")
	}
}
