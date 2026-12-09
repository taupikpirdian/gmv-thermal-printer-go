package ui

import (
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"other/go-printer-termal/domain"
)

type PrinterSettingsControls interface {
	PrinterSettings() domain.PrinterSettings
	SavePrinterSettings(domain.PrinterSettings) error
}
type printerForm struct {
	values         [3]string
	active, cursor int
	saving, failed bool
	warning        bool
	message        string
	printerOpen    bool
	printerChoice  int
}
type printerSavedMsg struct{ err error }

const printerSettingsCaption = "Save locally. New jobs use the saved settings."

var printerFieldLabels = [3]string{"Printer name", "Paper width (character columns)", "OFFSITE / legacy padding"}

var supportedPrinters = [2]string{"EPSON TM-U220 Receipt", "TM-U220IIB"}

func supportedPrinterIndex(name string) (int, bool) {
	for i, option := range supportedPrinters {
		if name == option {
			return i, true
		}
	}
	return 0, false
}

func (f *printerForm) selectPrinter() {
	f.values[0] = supportedPrinters[f.printerChoice]
	f.printerOpen = false
	f.message = ""
	f.failed, f.warning = false, false
}

func (m *Model) openPrinterSettings() {
	controls, ok := m.controls.(PrinterSettingsControls)
	if !ok {
		return
	}
	profile := controls.PrinterSettings()
	m.printerForm = printerForm{values: [3]string{profile.PrinterName, strconv.Itoa(profile.PaperWidth), strconv.Itoa(profile.Offsite)}, cursor: len([]rune(profile.PrinterName))}
	m.printerForm.printerChoice, _ = supportedPrinterIndex(profile.PrinterName)
	m.page = printerSettingsPage
	m.scroll = 0
	m.ensurePrinterFieldVisible()
}
func (m *Model) insertPrinterText(text string) {
	form := &m.printerForm
	if form.saving || form.active == 0 {
		return
	}
	var cleaned []rune
	for _, r := range text {
		if !unicode.IsControl(r) {
			cleaned = append(cleaned, r)
		}
	}
	value := []rune(form.values[form.active])
	limit := 256
	if form.active > 0 {
		limit = 6
	}
	if len(value) >= limit {
		return
	}
	cleaned = cleaned[:min(len(cleaned), limit-len(value))]
	out := append([]rune(nil), value[:form.cursor]...)
	out = append(out, cleaned...)
	out = append(out, value[form.cursor:]...)
	form.values[form.active] = string(out)
	form.cursor += len(cleaned)
	form.message = ""
	form.failed = false
}
func (m *Model) savePrinterForm() tea.Cmd {
	form := &m.printerForm
	if form.saving || m.testPrinting {
		return nil
	}
	if _, ok := supportedPrinterIndex(form.values[0]); !ok {
		form.failed = true
		form.message = "Choose EPSON TM-U220 Receipt or TM-U220IIB from the printer list."
		return nil
	}
	width, err := strconv.Atoi(strings.TrimSpace(form.values[1]))
	if err != nil {
		form.failed = true
		form.message = "Paper width must be a number between 10 and 200."
		return nil
	}
	offsite, err := strconv.Atoi(strings.TrimSpace(form.values[2]))
	if err != nil {
		form.failed = true
		form.message = "OFFSITE must be a number between 0 and 200."
		return nil
	}
	profile := domain.PrinterSettings{PrinterName: strings.TrimSpace(form.values[0]), PaperWidth: width, Offsite: offsite}
	if err := profile.Validate(); err != nil {
		form.failed = true
		form.message = err.Error()
		return nil
	}
	controls, ok := m.controls.(PrinterSettingsControls)
	if !ok {
		return nil
	}
	form.saving = true
	form.failed = false
	form.message = "Saving locally..."
	return func() tea.Msg { return printerSavedMsg{err: controls.SavePrinterSettings(profile)} }
}
func (m *Model) printerKey(key tea.KeyPressMsg) tea.Cmd {
	defer m.ensurePrinterFieldVisible()
	form := &m.printerForm
	command := strings.ToLower(key.String())
	if command == "ctrl+t" {
		return m.startTestPrint()
	}
	if command == "ctrl+c" {
		if form.saving {
			m.quitAfterSave = true
		} else if !m.stopping {
			m.stopping = true
			m.controls.Shutdown()
		}
		return nil
	}
	if form.saving {
		return nil
	}
	if form.active == 0 {
		if form.printerOpen {
			switch command {
			case "up", "left":
				form.printerChoice = (form.printerChoice + len(supportedPrinters) - 1) % len(supportedPrinters)
				return nil
			case "down", "right":
				form.printerChoice = (form.printerChoice + 1) % len(supportedPrinters)
				return nil
			case "enter", "space", " ":
				form.selectPrinter()
				return nil
			case "esc":
				form.printerOpen = false
				return nil
			case "tab", "shift+tab", "ctrl+s":
				form.selectPrinter()
			default:
				return nil
			}
		} else {
			switch command {
			case "enter", "space", " ", "up", "down":
				form.printerChoice, _ = supportedPrinterIndex(form.values[0])
				form.printerOpen = true
				return nil
			case "esc", "tab", "shift+tab", "ctrl+s":
			default:
				return nil
			}
		}
	}
	value := []rune(form.values[form.active])
	switch command {
	case "esc":
		m.page = dashboardPage
		m.scroll = 0
	case "ctrl+s":
		return m.savePrinterForm()
	case "enter":
		if form.active == 2 {
			return m.savePrinterForm()
		}
		form.active++
		form.cursor = len([]rune(form.values[form.active]))
	case "tab", "down":
		form.active = (form.active + 1) % 3
		form.cursor = len([]rune(form.values[form.active]))
	case "shift+tab", "up":
		form.active = (form.active + 2) % 3
		form.cursor = len([]rune(form.values[form.active]))
	case "left":
		form.cursor = max(0, form.cursor-1)
	case "right":
		form.cursor = min(len(value), form.cursor+1)
	case "home", "ctrl+a":
		form.cursor = 0
	case "end", "ctrl+e":
		form.cursor = len(value)
	case "ctrl+u":
		form.values[form.active] = ""
		form.cursor = 0
		form.message = ""
	case "backspace":
		if form.cursor > 0 {
			form.values[form.active] = string(append(value[:form.cursor-1], value[form.cursor:]...))
			form.cursor--
		}
		form.message = ""
	case "delete":
		if form.cursor < len(value) {
			form.values[form.active] = string(append(value[:form.cursor], value[form.cursor+1:]...))
		}
		form.message = ""
	default:
		if key.Text != "" {
			m.insertPrinterText(key.Text)
		}
	}
	return nil
}

func (m *Model) ensurePrinterFieldVisible() {
	if m.page != printerSettingsPage {
		return
	}
	usable := max(1, m.innerWidth()-4)
	count := func(text string) int { return len(strings.Split(ansi.Wrap(text, usable, ""), "\n")) }
	line := 2 + count(printerSettingsCaption) + 1
	for i := 0; i < m.printerForm.active; i++ {
		line += count(printerFieldLabels[i]) + 2
	}
	line += count(printerFieldLabels[m.printerForm.active])
	if m.printerForm.active == 0 && m.printerForm.printerOpen {
		line += 1 + m.printerForm.printerChoice
	}
	if line >= m.scroll+m.bodyHeight() {
		m.scroll = max(0, line-m.bodyHeight()+2)
	}
	if line-1 < m.scroll {
		m.scroll = max(0, line-1)
	}
}
func (m *Model) printerSettingsView() []string {
	width := m.innerWidth()
	usable := max(1, width-4)
	form := m.printerForm
	body := []string{muted.Render(printerSettingsCaption), ""}
	for i, label := range printerFieldLabels {
		labelStyle := muted
		if i == form.active {
			labelStyle = bold
		}
		body = append(body, ansi.Truncate(labelStyle.Render(label), usable, "…"))
		value := form.values[i]
		if i == 0 {
			value += " ▾"
		}
		if i == form.active && i > 0 {
			runes := []rune(value)
			start := 0
			for start < form.cursor && ansi.StringWidth(string(runes[start:form.cursor])) >= max(1, usable-4) {
				start++
			}
			cursor := " "
			if form.cursor < len(runes) {
				cursor = string(runes[form.cursor])
			}
			rest := min(len(runes), form.cursor+1)
			value = string(runes[start:form.cursor]) + lipgloss.NewStyle().Reverse(true).Render(cursor) + string(runes[rest:])
		}
		body = append(body, ansi.Truncate("› "+value, usable, "…"))
		if i == 0 && form.printerOpen {
			for choice, name := range supportedPrinters {
				option := "    " + name
				if choice == form.printerChoice {
					option = bold.Render("  > " + name)
				}
				body = append(body, ansi.Truncate(option, usable, "…"))
			}
		}
		body = append(body, "")
	}
	body = append(body, muted.Render("Paper width is not measured in millimeters."), muted.Render("OFFSITE is stored only; the current renderer does not apply it."), "")
	if form.message != "" {
		style := good
		if form.failed {
			style = bad
		} else if form.saving || form.warning {
			style = warning
		}
		body = append(body, style.Render(form.message), "")
	}
	body = append(body, "Printer: Enter Open / Select · ↑↓ Choose", "Tab Next field · Ctrl+U Clear number", "Ctrl+S Save · Ctrl+T Test Print (saved settings) · Esc Cancel")
	return strings.Split(card("PRINTER SETTINGS", body, width), "\n")
}
