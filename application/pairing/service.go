// Package pairing defines the future backend boundary without assuming a live API.
package pairing

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Status string

const (
	Unavailable Status = "unavailable"
	Unpaired    Status = "unpaired"
	Requesting  Status = "requesting"
	CodeReady   Status = "code_ready"
	Paired      Status = "paired"
	Expired     Status = "expired"
	Error       Status = "error"
)

type CodeRequest struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Hostname   string `json:"hostname"`
	AppVersion string `json:"app_version"`
}
type CodeResponse struct {
	PairingID string    `json:"pairing_id"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}
type StatusRequest struct {
	DeviceID  string `json:"device_id"`
	PairingID string `json:"pairing_id"`
}
type StatusResponse struct {
	Status Status `json:"status"`
}

// Backend must authenticate requests independently of DeviceID. HTTP transport,
// endpoints, provisioning, expiry and rate limits remain backend responsibilities.
type Backend interface {
	RequestCode(context.Context, CodeRequest) (CodeResponse, error)
	CheckStatus(context.Context, StatusRequest) (StatusResponse, error)
}
type State struct {
	Status    Status    `json:"status"`
	PairingID string    `json:"pairing_id,omitempty"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}
type Service struct {
	mu      sync.Mutex
	backend Backend
	request CodeRequest
	state   State
	now     func() time.Time
	busy    bool
}

func New(b Backend, r CodeRequest) *Service {
	status := Unpaired
	if b == nil {
		status = Unavailable
	}
	return &Service{backend: b, request: r, state: State{Status: status}, now: time.Now}
}
func (s *Service) expire() {
	if s.state.Status == CodeReady && !s.now().Before(s.state.ExpiresAt) {
		s.state.Status = Expired
		s.state.Code = ""
	}
}
func (s *Service) Snapshot() State { s.mu.Lock(); defer s.mu.Unlock(); s.expire(); return s.state }
func (s *Service) Request(ctx context.Context) error {
	s.mu.Lock()
	if s.backend == nil {
		s.mu.Unlock()
		return errors.New("pairing backend is not configured")
	}
	if s.busy {
		s.mu.Unlock()
		return errors.New("pairing request already in progress")
	}
	s.busy = true
	s.state = State{Status: Requesting}
	s.mu.Unlock()
	response, err := s.backend.RequestCode(ctx, s.request)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	if err != nil {
		s.state = State{Status: Error}
		return errors.New("pairing backend request failed")
	}
	valid := response.PairingID != "" && len(response.Code) == 6 && response.ExpiresAt.After(s.now()) && !response.ExpiresAt.After(s.now().Add(5*time.Minute))
	for _, r := range response.Code {
		if r < '0' || r > '9' {
			valid = false
		}
	}
	if !valid {
		s.state = State{Status: Error}
		return errors.New("pairing backend returned an invalid six-digit code or expiry")
	}
	s.state = State{Status: CodeReady, PairingID: response.PairingID, Code: response.Code, ExpiresAt: response.ExpiresAt}
	return nil
}
func (s *Service) Refresh(ctx context.Context) error {
	s.mu.Lock()
	s.expire()
	if s.backend == nil {
		s.mu.Unlock()
		return errors.New("pairing backend is not configured")
	}
	if s.state.Status != CodeReady || s.busy {
		s.mu.Unlock()
		return nil
	}
	request := StatusRequest{DeviceID: s.request.DeviceID, PairingID: s.state.PairingID}
	s.busy = true
	s.mu.Unlock()
	response, err := s.backend.CheckStatus(ctx, request)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	s.expire()
	if err != nil {
		return errors.New("pairing status check failed")
	}
	switch response.Status {
	case Paired:
		s.state.Status = Paired
		s.state.Code = ""
	case Expired:
		s.state.Status = Expired
		s.state.Code = ""
	case Unpaired, CodeReady: // The backend still considers the code pending.
	default:
		return errors.New("invalid pairing status from backend")
	}
	return nil
}
