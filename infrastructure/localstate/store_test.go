package localstate

import (
	"os"
	"other/go-printer-termal/domain"
	"path/filepath"
	"testing"
)

func TestIdentityPersistsAndInstallationsDiffer(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	s, err := Open(a)
	if err != nil {
		t.Fatal(err)
	}
	id := s.DeviceID()
	if len(id) != 36 {
		t.Fatalf("invalid UUID: %q", id)
	}
	if _, err := Open(a); err == nil {
		t.Fatal("second instance acquired same identity")
	}
	s.Close()
	s, err = Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.DeviceID() != id {
		t.Fatal("identity changed")
	}
	other, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if other.DeviceID() == id {
		t.Fatal("two installations share identity")
	}
}

func TestRecoveryAndPersistentDedupAndOutbox(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.PrintJob{JobID: "job-1", DeviceID: s.DeviceID(), Action: "print"}
	if _, duplicate, err := s.Accept(job); err != nil || duplicate {
		t.Fatalf("accept: %t %v", duplicate, err)
	}
	if err := s.SetStatus(job.JobID, domain.JobProcessing, "processing"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.Records()[0].Status; got != domain.JobUncertain {
		t.Fatalf("got %s", got)
	}
	if _, duplicate, err := s.Accept(job); err != nil || !duplicate {
		t.Fatalf("dedup lost: %v", err)
	}
	if len(s.Pending()) != 0 {
		t.Fatal("uncertain job was requeued")
	}
	acks := s.Acks()
	if len(acks) != 4 {
		t.Fatalf("outbox: %d", len(acks))
	}
	if err := s.ConfirmAck(acks[0].EventID); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if len(s.Acks()) != 3 {
		t.Fatal("ack confirmation not durable")
	}
}

func TestCorruptStateNeverSilentlyResets(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("accepted corrupt state")
	}
}

func TestQueuedPayloadSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.PrintJob{JobID: "queued", DeviceID: s.DeviceID(), Action: "print", Payload: domain.Payload{NoOrder: "INV-1"}}
	if _, _, err := s.Accept(job); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if pending := s.Pending(); len(pending) != 1 || pending[0].Job.Payload.NoOrder != "INV-1" {
		t.Fatalf("lost queue: %+v", pending)
	}
}
