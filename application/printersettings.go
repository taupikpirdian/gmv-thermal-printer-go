package application

import (
	"errors"
	"other/go-printer-termal/domain"
	"strings"
	"sync"
)

type PrinterSettingsRepository interface {
	PrinterSettings() (domain.PrinterSettings, bool)
	SavePrinterSettings(domain.PrinterSettings) error
}
type PrinterSettingsService struct {
	updateMu      sync.Mutex
	mu            sync.RWMutex
	repo          PrinterSettingsRepository
	current       domain.PrinterSettings
	saved, closed bool
}

func NewPrinterSettings(repo PrinterSettingsRepository, fallback domain.PrinterSettings) (*PrinterSettingsService, error) {
	current, saved := repo.PrinterSettings()
	if !saved {
		current = fallback
	}
	current.PrinterName = strings.TrimSpace(current.PrinterName)
	if err := current.Validate(); err != nil {
		return nil, err
	}
	return &PrinterSettingsService{repo: repo, current: current, saved: saved}, nil
}
func (s *PrinterSettingsService) Current() domain.PrinterSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}
func (s *PrinterSettingsService) Saved() bool { s.mu.RLock(); defer s.mu.RUnlock(); return s.saved }
func (s *PrinterSettingsService) Save(settings domain.PrinterSettings) error {
	settings.PrinterName = strings.TrimSpace(settings.PrinterName)
	if err := settings.Validate(); err != nil {
		return err
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.closed {
		return errors.New("printer settings are closing; restart the agent to edit them")
	}
	err := s.repo.SavePrinterSettings(settings)
	if err != nil && !errors.Is(err, domain.ErrCommitUncertain) {
		return err
	}
	s.mu.Lock()
	s.current = settings
	s.saved = true
	s.mu.Unlock()
	return err
}

// Close waits for an in-progress save before the state store can be closed.
func (s *PrinterSettingsService) Close() {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	s.closed = true
}
