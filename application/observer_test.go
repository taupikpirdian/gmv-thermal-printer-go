package application

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/infrastructure/localstate"
	"other/go-printer-termal/internal/monitor"
)

func TestProcessorReportsRealDurableTransitions(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := monitor.New(monitor.Info{DryRun: true}, 0, nil)
	p := NewJobProcessor(s, &mockInvoicePrinter{outcome: domain.PrintOutcome{Status: domain.JobSubmitted}}, s.DeviceID(), false)
	p.SetObserver(m)
	raw := command(s.DeviceID(), "observed")
	if err := p.Accept(raw, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Snapshot().Stats; got.Received != 1 || got.Pending != 1 {
		t.Fatalf("admission: %+v", got)
	}
	if _, err := p.ProcessNext(); err != nil {
		t.Fatal(err)
	}
	if err := p.Accept(raw, false); err != nil {
		t.Fatal(err)
	}
	got := m.Snapshot().Stats
	if got.Pending != 0 || got.Processed != 1 || got.Simulated != 1 || got.Duplicate != 1 || got.Verified != 0 {
		t.Fatalf("outcomes: %+v", got)
	}
}

func TestIncomingPayloadRecordedInFull(t *testing.T) {
	s, err := localstate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	m := monitor.New(monitor.Info{DryRun: true}, 0, nil)
	dir := t.TempDir()
	var output bytes.Buffer
	logger, err := monitor.NewLogger(m, monitor.LogOptions{Directory: dir, Output: &output})
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()
	p := NewJobProcessor(s, &mockInvoicePrinter{}, s.DeviceID(), false)
	p.SetObserver(m)
	raw := bytes.Replace(command(s.DeviceID(), "full-payload"), []byte(`"GMV"`), []byte(`"`+strings.Repeat("merchant", 600)+`"`), 1)
	// Include an unknown field: logging must preserve the incoming envelope before decoding.
	raw = append(raw[:len(raw)-1], []byte(`,"extra":"original-tail"}`)...)
	for _, body := range [][]byte{raw, raw, []byte(`{"malformed":`)} {
		_ = p.Accept(body, false)
	}
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(dir, "agent.log"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"file": disk, "headless": output.Bytes()} {
		var payloads []string
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			var entry monitor.Entry
			if err := json.Unmarshal(line, &entry); err != nil {
				t.Fatal(err)
			}
			const prefix = "Print command received | payload="
			if strings.HasPrefix(entry.Message, prefix) {
				payloads = append(payloads, strings.TrimPrefix(entry.Message, prefix))
			}
		}
		if len(payloads) != 3 {
			t.Fatalf("%s: expected 3 received payloads, got %d", name, len(payloads))
		}
		if payloads[0] != string(raw) || payloads[1] != string(raw) || payloads[2] != `{"malformed":` {
			t.Fatalf("%s: incoming payload changed or truncated", name)
		}
	}
	for _, entry := range m.Snapshot().Activity {
		if strings.Contains(entry.Message, "payload=") {
			t.Fatal("payload crowded recent activity")
		}
	}
}
