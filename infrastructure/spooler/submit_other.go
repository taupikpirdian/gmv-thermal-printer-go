//go:build !windows

package spooler

import "other/go-printer-termal/domain"

func Supported() bool { return false }
func submit(string, []byte) domain.PrintOutcome {
	return domain.PrintOutcome{Status: domain.JobFailed, Message: "Physical printing is supported only on Windows; use dry-run for testing"}
}
