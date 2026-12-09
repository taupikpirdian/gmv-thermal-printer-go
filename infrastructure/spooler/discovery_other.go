//go:build !windows

package spooler

import "other/go-printer-termal/domain"

func discoverPrinters() ([]domain.DiscoveredPrinter, error) { return nil, ErrDiscoveryUnsupported }
func validatePrinter(string) error                          { return ErrDiscoveryUnsupported }
