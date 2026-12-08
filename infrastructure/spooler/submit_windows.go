package spooler

import (
	"github.com/alexbrainman/printer"
	"other/go-printer-termal/domain"
)

func Supported() bool { return true }
func submit(name string, data []byte) domain.PrintOutcome {
	p, err := printer.Open(name)
	if err != nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Cannot open configured Windows printer"}
	}
	defer p.Close()
	if err := p.StartRawDocument("GMV Receipt"); err != nil {
		return domain.PrintOutcome{Status: domain.JobFailed, Message: "Cannot start Windows print document"}
	}
	n, err := p.Write(data)
	endErr := p.EndDocument()
	if err != nil || n != len(data) || endErr != nil {
		return domain.PrintOutcome{Status: domain.JobUncertain, Message: "Printer submission was interrupted; manual reconciliation required before reprinting"}
	}
	return domain.PrintOutcome{Status: domain.JobSubmitted, Message: "Print job submitted to Windows spooler; physical printing is not verified"}
}
