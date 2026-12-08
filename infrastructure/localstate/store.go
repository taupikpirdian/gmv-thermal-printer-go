// Package localstate owns the private, single-process durable device/job state.
package localstate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"other/go-printer-termal/domain"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type snapshot struct {
	Version  int                         `json:"version"`
	DeviceID string                      `json:"device_id"`
	Jobs     map[string]domain.JobRecord `json:"jobs"`
	Outbox   []domain.Acknowledgement    `json:"outbox"`
	Printer  *domain.PrinterSettings     `json:"printer_settings,omitempty"`
}

type Store struct {
	mu      sync.Mutex
	dir     string
	lock    *os.File
	state   snapshot
	syncDir func(string) error
}

func UUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}

func validUUID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	_, err := hex.DecodeString(s[:8] + s[9:13] + s[14:18] + s[19:23] + s[24:])
	return err == nil
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "agent.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("data directory is already in use or cannot be locked: %w", err)
	}
	s := &Store{dir: dir, lock: f, syncDir: syncDirectory}
	fail := func(err error) (*Store, error) { s.Close(); return nil, err }
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		id, err := UUID()
		if err != nil {
			return fail(err)
		}
		s.state = snapshot{Version: 1, DeviceID: id, Jobs: map[string]domain.JobRecord{}}
		if err := s.save(s.state); err != nil {
			return fail(err)
		}
	} else if err != nil {
		return fail(err)
	} else if err := json.Unmarshal(b, &s.state); err != nil {
		return fail(fmt.Errorf("corrupt device state: %w", err))
	}
	if s.state.Version != 1 || !validUUID(s.state.DeviceID) || s.state.Jobs == nil {
		return fail(errors.New("invalid device state; refusing to reset identity/history"))
	}
	if s.state.Printer != nil {
		if err := s.state.Printer.Validate(); err != nil {
			return fail(fmt.Errorf("invalid saved printer settings: %w", err))
		}
	}
	for id, r := range s.state.Jobs {
		if id != r.Job.JobID || r.Job.DeviceID != s.state.DeviceID {
			return fail(errors.New("invalid job identity in state"))
		}
		switch r.Status {
		case domain.JobReceived, domain.JobProcessing, domain.JobSubmitted, domain.JobSuccess, domain.JobFailed, domain.JobUncertain:
		default:
			return fail(errors.New("invalid job status in state"))
		}
	}
	// Processing may have reached the physical printer. Never replay it.
	for _, r := range s.Records() {
		if r.Status == domain.JobProcessing {
			if err := s.SetStatus(r.Job.JobID, domain.JobUncertain, "Agent stopped during printing; manual reconciliation required"); err != nil {
				return fail(err)
			}
		}
	}
	return s, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lock == nil {
		return nil
	}
	err := s.lock.Close()
	s.lock = nil
	return err
}
func (s *Store) DeviceID() string { s.mu.Lock(); defer s.mu.Unlock(); return s.state.DeviceID }

// save fsyncs a private temporary file before atomically replacing the snapshot.
func (s *Store) save(next snapshot) error {
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".state-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(name, filepath.Join(s.dir, "state.json")); err != nil {
		return err
	}
	if err := s.syncDir(s.dir); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrCommitUncertain, err)
	}
	return nil
}

func (s *Store) copyState() snapshot {
	next := snapshot{Version: 1, DeviceID: s.state.DeviceID, Jobs: make(map[string]domain.JobRecord, len(s.state.Jobs)), Outbox: append([]domain.Acknowledgement(nil), s.state.Outbox...)}
	next.Printer = s.state.Printer
	for k, v := range s.state.Jobs {
		next.Jobs[k] = v
	}
	return next
}
func (s *Store) commit(next snapshot) error {
	if s.lock == nil {
		return errors.New("store closed")
	}
	err := s.save(next)
	if err == nil || errors.Is(err, domain.ErrCommitUncertain) {
		s.state = next
	}
	return err
}
func newAck(device, id string, status domain.JobStatus, message string) (domain.Acknowledgement, error) {
	event, err := UUID()
	return domain.Acknowledgement{EventID: event, JobID: id, DeviceID: device, Status: status, Message: message, Timestamp: time.Now().UTC()}, err
}

func (s *Store) Accept(job domain.PrintJob) (domain.JobRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job.JobID == "" || job.DeviceID != s.state.DeviceID {
		return domain.JobRecord{}, false, errors.New("invalid job identity")
	}
	old, exists := s.state.Jobs[job.JobID]
	status, message := domain.JobReceived, "Print job queued"
	if exists {
		status = domain.JobDuplicate
		message = "Job already recorded; previous status: " + string(old.Status)
	}
	ack, err := newAck(s.state.DeviceID, job.JobID, status, message)
	if err != nil {
		return old, exists, err
	}
	next := s.copyState()
	if !exists {
		pending := 0
		for _, r := range next.Jobs {
			if r.Status == domain.JobReceived {
				pending++
			}
		}
		if pending >= 100 {
			return old, false, domain.ErrQueueFull
		}
		old = domain.JobRecord{Job: job, Status: domain.JobReceived, Message: message, ReceivedAt: ack.Timestamp, UpdatedAt: ack.Timestamp}
		next.Jobs[job.JobID] = old
	}
	next.Outbox = append(next.Outbox, ack)
	return old, exists, s.commit(next)
}

func (s *Store) SetStatus(id string, status domain.JobStatus, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.state.Jobs[id]
	if !ok {
		return errors.New("job not found")
	}
	ack, err := newAck(s.state.DeviceID, id, status, message)
	if err != nil {
		return err
	}
	r.Status, r.Message, r.UpdatedAt = status, message, ack.Timestamp
	next := s.copyState()
	next.Jobs[id] = r
	next.Outbox = append(next.Outbox, ack)
	return s.commit(next)
}
func (s *Store) Reject(id, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ack, err := newAck(s.state.DeviceID, id, domain.JobFailed, message)
	if err != nil {
		return err
	}
	next := s.copyState()
	next.Outbox = append(next.Outbox, ack)
	return s.commit(next)
}
func (s *Store) Records() []domain.JobRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]domain.JobRecord, 0, len(s.state.Jobs))
	for _, r := range s.state.Jobs {
		records = append(records, r)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ReceivedAt.Before(records[j].ReceivedAt) })
	return records
}
func (s *Store) Pending() []domain.JobRecord {
	var out []domain.JobRecord
	for _, r := range s.Records() {
		if r.Status == domain.JobReceived {
			out = append(out, r)
		}
	}
	return out
}
func (s *Store) Acks() []domain.Acknowledgement {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.Acknowledgement(nil), s.state.Outbox...)
}
func (s *Store) ConfirmAck(eventID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.copyState()
	for i, a := range next.Outbox {
		if a.EventID == eventID {
			next.Outbox = append(next.Outbox[:i], next.Outbox[i+1:]...)
			return s.commit(next)
		}
	}
	return nil
}
