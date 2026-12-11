package application

import (
	"fmt"
	"other/go-printer-termal/domain"
	"strings"
	"unicode/utf8"
)

type PrintInvoiceUseCase struct {
	PaperWidth int
}

func (uc PrintInvoiceUseCase) Execute(p PrinterEngine, payload domain.Payload) error {
	width := uc.PaperWidth
	if width <= 0 {
		width = 48
	}
	line := domain.RepeatRune('-', width)

	if payload.Logo != "" {
		_ = p.PrintImageURLScaled(payload.Logo, 200)
	}
	p.AlignCenter()
	p.BoldOn()
	p.AppendRaw(strings.ToUpper(payload.MerchantName) + "\n")
	p.BoldOff()
	p.AppendRaw("Telp. " + payload.Header.Phone + "\n")
	p.NewLine()
	title := payload.Header.Title
	if payload.TypeTransaction == "purchase" {
		title = "NOTA PEMBELIAN"
	} else if payload.TypeTransaction == "selling" {
		title = "NOTA PENJUALAN"
	} else if title == "" {
		title = "NOTA"
	}
	p.BoldOn()
	p.AppendRaw(strings.ToUpper(title) + "\n")
	p.BoldOff()

	p.AlignLeft()
	domain.PrintInvoiceItem(p, width, "No.", payload.NoOrder)
	domain.PrintInvoiceItem(p, width, "Tgl.", payload.Tanggal)
	p.NewLine()
	p.AppendRaw("Kepada Yth.\n")
	p.BoldOn()
	p.AppendRaw(strings.ToUpper(payload.CustomerName) + "\n")
	p.BoldOff()
	if payload.CustomerPhone != "" && payload.CustomerPhone != "-" {
		p.AppendRaw(payload.CustomerPhone + "\n")
	}
	p.AppendRaw(line + "\n")

	p.AlignLeft()
	p.AppendRaw(invoiceTableRow(width, []string{"Valuta", "Jumlah", "Kurs", "Subtotal"}) + "\n")
	p.AppendRaw(line + "\n")
	for _, d := range payload.DetailOrder {
		amount := numberValue(d.Amount)
		total := numberValue(d.Total)
		currency := d.Currency
		if d.Denom != "" {
			denom := d.Denom
			if strings.Contains(denom, ".") {
				denom = strings.TrimSuffix(strings.TrimRight(denom, "0"), ".")
			}
			currency += " " + denom
		}
		p.AppendRaw(invoiceTableRow(width, []string{currency, domain.FormatNumberID(amount), d.Rate, domain.FormatNumberID(total)}) + "\n")
	}
	p.AppendRaw(line + "\n")
	domain.PrintInvoiceItem(p, width, "TOTAL", domain.FormatNumberID(payload.Total))
	p.AppendRaw(line + "\n")
	p.AppendRaw("PEMBAYARAN\n")
	for _, payment := range payload.SummaryPayment {
		item, ok := payment.(map[string]any)
		if !ok {
			continue
		}
		method, _ := item["metode"].(string)
		if method == "Cash" {
			method = "Kas"
		}
		amount := numberValue(item["amount"])
		domain.PrintInvoiceItem(p, width, method, domain.FormatNumberID(amount))
	}
	if len(payload.SummaryPayment) == 0 {
		method := strings.ReplaceAll(payload.MetodePembayaran, "Cash", "Kas")
		domain.PrintInvoiceItem(p, width, method, domain.FormatNumberID(payload.MoneyReceived))
	}
	p.AppendRaw(line + "\n")

	domain.PrintInvoiceItem(p, width, "Sumber Dana", payload.SourceOfFund)
	purposeLabel := "Tujuan Trans"
	domain.PrintInvoiceItem(p, width, purposeLabel, payload.TransactionPurpose)
	if payload.TypeTransaction != "purchase" && payload.Footer.Statement != "" {
		p.AppendRaw(line + "\n")
		domain.PrintLeftAlignedText(p, width, payload.Footer.Statement)
	}
	p.AppendRaw(line + "\n")
	domain.PrintInvoiceItem(p, width, "Teller,", "Diterima,")
	p.NewLines(4)
	kasir := domain.ProcessName(payload.KasirName)
	customer := domain.ProcessName(payload.CustomerName)
	domain.PrintInvoiceItem(p, width, "( "+kasir+" )", "( "+customer+" )")
	p.NewLines(2)
	p.AppendRaw(line + "\n")
	domain.PrintLeftAlignedText(p, width, strings.ReplaceAll(payload.Footer.NoteID, "<br>", "\n"))
	domain.PrintLeftAlignedText(p, width, strings.ReplaceAll(payload.Footer.NoteEN, "<br>", "\n"))
	p.NewLines(6)
	p.SizeReset()
	return nil
}

func numberValue(value any) int64 {
	switch n := value.(type) {
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case string:
		var parsed int64
		_, _ = fmt.Sscan(n, &parsed)
		return parsed
	default:
		return 0
	}
}

func invoiceTableRow(width int, columns []string) string {
	columnWidths := []int{8, 10, 9, width - 30}
	if columnWidths[3] < 5 {
		columnWidths = []int{6, 8, 7, width - 24}
	}
	var row strings.Builder
	for index, value := range columns {
		if index >= len(columnWidths) {
			break
		}
		columnWidth := columnWidths[index]
		if utf8.RuneCountInString(value) > columnWidth {
			value = string([]rune(value)[:columnWidth])
		}
		if index > 0 {
			row.WriteByte(' ')
		}
		padding := columnWidth - utf8.RuneCountInString(value)
		if index == 0 {
			row.WriteString(value)
			row.WriteString(strings.Repeat(" ", padding))
		} else {
			row.WriteString(strings.Repeat(" ", padding))
			row.WriteString(value)
		}
	}
	return row.String()
}
