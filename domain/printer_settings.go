package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

type PrinterSettings struct {
	PrinterName string `json:"printer_name"`
	PaperWidth  int    `json:"paper_width"`
	Offsite     int    `json:"offsite"`
}

// ErrCommitUncertain means state replacement completed but its directory flush failed.
var ErrCommitUncertain = errors.New("state was replaced but disk durability could not be confirmed")

func (s PrinterSettings) Validate() error {
	if !utf8.ValidString(s.PrinterName) || strings.TrimSpace(s.PrinterName) == "" || utf8.RuneCountInString(s.PrinterName) > 256 {
		return errors.New("printer name must contain 1–256 characters")
	}
	for _, r := range s.PrinterName {
		if unicode.IsControl(r) {
			return errors.New("printer name cannot contain control characters")
		}
	}
	return s.validateLayout()
}

// ValidateInitial permits an unconfigured installation without inventing a queue.
func (s PrinterSettings) ValidateInitial() error {
	if s.PrinterName != "" {
		return s.Validate()
	}
	return s.validateLayout()
}

func (s PrinterSettings) validateLayout() error {
	if s.PaperWidth < 10 || s.PaperWidth > 200 {
		return errors.New("paper width must be between 10 and 200 character columns")
	}
	if s.Offsite < 0 || s.Offsite > 200 {
		return errors.New("OFFSITE must be between 0 and 200")
	}
	return nil
}

// DiscoveredPrinter describes an installed queue, never a model alias.
type DiscoveredPrinter struct {
	Name       string
	DriverName string
	PortName   string
	Status     string
	Default    bool
}
