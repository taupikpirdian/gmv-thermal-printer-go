//go:build !windows

package desktop

import "time"

type nativeHost struct{}

func RequestExit(time.Duration) error { return nil }

func Supported() bool                  { return false }
func Open(bool) (*Host, bool, error)   { return nil, false, nil }
func ReportError(error)                {}
func (h *Host) Present(string, Status) {}
func (h *Host) Hide()                  {}
func (h *Host) Close()                 {}
