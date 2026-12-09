package application

import (
	"errors"
	"other/go-printer-termal/domain"
	"sync"
)

type PrinterSettingsRepository interface {
	PrinterSettings() (domain.PrinterSettings, bool)
	SavePrinterSettings(domain.PrinterSettings) error
}
type PrinterSettingsService struct {
	updateMu      sync.Mutex
	mu            sync.RWMutex
	validateQueue func(string) error
	repo          PrinterSettingsRepository
	current       domain.PrinterSettings
	saved, closed bool
}

func NewPrinterSettings(repo PrinterSettingsRepository, fallback domain.PrinterSettings, validators ...func(string) error) (*PrinterSettingsService, error) {
	current, saved := repo.PrinterSettings()
	if !saved {
		current = fallback
	}
	if err := current.ValidateInitial(); err != nil {
		return nil, err
	}
	s := &PrinterSettingsService{repo: repo, current: current, saved: saved}
	if len(validators) > 0 {
		s.validateQueue = validators[0]
	}
	return s, nil
}
func (s *PrinterSettingsService) Current() domain.PrinterSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}
func (s *PrinterSettingsService) Saved() bool { s.mu.RLock(); defer s.mu.RUnlock(); return s.saved }
func (s *PrinterSettingsService) Save(settings domain.PrinterSettings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if s.closed {
		return errors.New("printer settings are closing; restart the agent to edit them")
	}
	if s.validateQueue != nil {
		if err := s.validateQueue(settings.PrinterName); err != nil {
			return err
		}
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
