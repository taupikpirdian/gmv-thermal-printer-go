//go:build !windows

package spooler

func queryPrinterStatus(string) string { return "unknown" }
