//go:build !windows

package spooler

func queryPrinterObservation(string) printerObservation {
	return printerObservation{status: "unknown", detail: "printer status requires Windows"}
}
