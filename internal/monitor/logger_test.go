package monitor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingJSONLogsAndHeadlessRedaction(t *testing.T) {
	dir := t.TempDir()
	m := New(Info{}, 0, []string{"secret-value"})
	var output bytes.Buffer
	logger, err := NewLogger(m, LogOptions{Directory: dir, Output: &output, MaxBytes: 300, Backups: 2})
	if err != nil {
		t.Fatal(err)
	}
	logger.Write([]byte("password=secret-value\n"))
	for i := 0; i < 15; i++ {
		m.Log("info", "bounded detail log entry for rotation")
	}
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > 3 {
		t.Fatal("too many rotating files")
	}
	for _, f := range entries {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "secret-value") {
			t.Fatal("file leaked credential")
		}
		for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
			if len(line) > 0 && !json.Valid(line) {
				t.Fatalf("invalid JSON log: %s", line)
			}
		}
	}
	if strings.Contains(output.String(), "secret-value") || !strings.Contains(output.String(), "[REDACTED]") {
		t.Fatal("headless output not redacted")
	}
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		if !json.Valid(line) {
			t.Fatal("headless output not structured")
		}
	}
}

func TestSlowLogOutputDoesNotBlockEvents(t *testing.T) {
	m := New(Info{}, 0, nil)
	// No logging consumer is needed for the monitor to keep state up to date.
	for i := 0; i < 2000; i++ {
		m.Log("warn", "queued without a consumer")
	}
	if s := m.Snapshot(); s.DroppedLogs == 0 || len(s.Logs) != LogLimit {
		t.Fatal("log overload was not bounded/visible")
	}
}
