//go:build !windows

package spooler

func queryPrinterObservation(name string) printerObservation {
	if name == "" {
		return printerObservation{status: "not_configured", detail: "Choose a printer in P — Printer Settings"}
	}
	return printerObservation{status: "unknown", detail: "printer status requires Windows"}
}
