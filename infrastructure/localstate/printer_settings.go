package localstate

import (
	"other/go-printer-termal/domain"
	"strings"
)

func (s *Store) PrinterSettings() (domain.PrinterSettings, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Printer == nil {
		return domain.PrinterSettings{}, false
	}
	return *s.state.Printer, true
}
func (s *Store) SavePrinterSettings(settings domain.PrinterSettings) error {
	settings.PrinterName = strings.TrimSpace(settings.PrinterName)
	if err := settings.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.copyState()
	next.Printer = &settings
	return s.commit(next)
}
