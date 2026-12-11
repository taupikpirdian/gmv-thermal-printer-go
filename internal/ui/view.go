package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *Model) innerWidth() int {
	if m.width < 50 {
		return max(1, m.width-2)
	}
	return max(1, min(128, m.width-4))
}
func (m *Model) bodyHeight() int { return max(1, m.height-5) }
func (m *Model) maxScroll() int  { return max(0, len(m.body())-m.bodyHeight()) }
func (m *Model) body() []string {
	switch m.page {
	case detailsPage:
		return m.details()
	case logsPage:
		return m.logs()
	case printerSettingsPage:
		return m.printerSettingsView()
	default:
		return m.dashboard()
	}
}

func (m *Model) View() tea.View {
	w := m.innerWidth()
	title := bold.Render("GMV PRINT AGENT")
	badge := status(m.connectionLabel())
	gap := max(2, w-ansi.StringWidth(title)-ansi.StringWidth(badge))
	heading := title + strings.Repeat(" ", gap) + badge
	if w < 34 {
		heading = bold.Render("GMV") + "  " + badge
	}
	mode := "Production"
	if m.state.Info.DryRun {
		mode = warning.Render("Dry Run")
	}
	meta := displayVersion(m.state.Info.Version) + "  ·  Uptime " + duration(m.now.Sub(m.state.StartedAt)) + "  ·  " + mode
	if w < 34 {
		meta = mode + " · " + displayVersion(m.state.Info.Version) + " · " + duration(m.now.Sub(m.state.StartedAt))
	}
	if w >= 86 {
		meta = "Garuda Multi Valasindo  ·  " + meta
	}
	body := m.body()
	height := m.bodyHeight()
	start := min(m.scroll, max(0, len(body)-height))
	if m.page == logsPage && m.followLogs {
		start = max(0, len(body)-height)
	}
	lines := []string{heading, meta, ""}
	lines = append(lines, body[start:min(len(body), start+height)]...)
	hint := ""
	if len(body) > height {
		hint = fmt.Sprintf("↑/↓ Scroll  ·  %d–%d/%d", start+1, min(start+height, len(body)), len(body))
	}
	if m.page != dashboardPage {
		if hint != "" {
			hint += "  ·  "
		}
		hint += "Esc Return to Dashboard"
	}
	if m.state.DroppedLogs > 0 {
		hint += fmt.Sprintf("  ·  %d log entries dropped", m.state.DroppedLogs)
	}
	if m.copying || m.copyNotice != "" && time.Now().Before(m.copyUntil) {
		style := good
		if m.copyWarning || m.copying {
			style = warning
		}
		notice := style.Render(m.copyNotice)
		if hint != "" {
			notice += "  ·  " + hint
		}
		hint = notice
	}
	if m.testPrinting || m.testPrintNotice != "" && time.Now().Before(m.testPrintUntil) {
		style := good
		if m.testPrinting || m.testPrintWarning {
			style = warning
		}
		hint = style.Render(m.testPrintNotice)
	}
	footer := shortcuts(w)
	if m.hideWindow != nil {
		footer = strings.ReplaceAll(footer, "Quit", "Hide")
	}
	if m.page == printerSettingsPage {
		footer = "Tab Next  Enter Next / Save  Ctrl+S Save  Ctrl+T Test Print  Esc Cancel"
		if w < 54 {
			footer = "Ctrl+S Save  Ctrl+T Test Print  Esc Cancel"
		}
		if w < 24 {
			footer = "^S Save ^T Test Esc Back"
		}
	}
	lines = append(lines, muted.Render(hint), footer)
	if m.height < 6 {
		lines = []string{"Q Quit  ·  " + m.connectionLabel()}
	}
	if m.hideWindow != nil {
		for i := range lines {
			lines[i] = strings.ReplaceAll(lines[i], "Q Quit", "Q Hide")
		}
	}
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…")
	}
	content := strings.Join(lines, "\n")
	if m.width >= 50 {
		content = lipgloss.NewStyle().PaddingLeft(2).Render(content)
	}
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m *Model) dashboard() []string {
	w := m.innerWidth()
	two := w >= 76
	cw := w
	if two {
		cw = (w - 2) / 2
	}
	device := m.devicePanel(cw)
	height := lipgloss.Height(device)
	main := m.mainPanel(cw, height)
	var parts []string
	if two {
		parts = []string{lipgloss.JoinHorizontal(lipgloss.Top, main, "  ", device)}
	} else {
		parts = []string{main, device}
	}
	spacer := ""
	if m.height >= 28 {
		spacer = "\n"
	}
	top := strings.Join(parts, "\n")
	stats := m.statisticCards(w)
	base := top + "\n" + spacer + stats + "\n" + spacer
	used := len(strings.Split(strings.TrimSuffix(base, "\n"), "\n"))
	available := max(1, min(5, m.bodyHeight()-used-3))
	var activity []string
	for i, e := range m.recentActivity() {
		if i >= available {
			break
		}
		line := muted.Render(e.Timestamp.Local().Format("15:04:05")) + "  " + activityStyle(e).Render(e.Message)
		activity = append(activity, ansi.Truncate(line, max(1, w-4), "…"))
	}
	if len(activity) == 0 {
		activity = []string{muted.Render("No activity yet")}
	}
	return strings.Split(base+card("RECENT ACTIVITY", activity, w), "\n")
}

func (m *Model) devicePanel(w int) string {
	s := m.state
	fields := []field{{"Device name", s.Info.DeviceName}, {"Device ID", shortID(s.Info.DeviceID)}, {"Server", status(s.MQTT)}, {"Print subscription", m.subscriptionLabel()}, {"Printer name", s.PrinterSettings.PrinterName}, {"Printer status", status(s.Printer)}, {"Device pairing", status(s.Pairing)}, {"Paired browsers", m.pairedBrowserCount()}, {"Last heartbeat", m.heartbeatAge()}}
	var body []string
	for _, f := range fields {
		value := f.value
		if value == "" {
			value = "—"
		}
		body = append(body, ansi.Truncate(muted.Render(f.label+": ")+value, max(1, w-4), "…"))
	}
	return card("DEVICE STATUS", body, w)
}
func (m *Model) mainPanel(w, height int) string {
	current := m.printPresentation()
	style := bold
	switch current.tone {
	case "success":
		style = style.Foreground(lipgloss.Color("2"))
	case "warning":
		style = style.Foreground(lipgloss.Color("3"))
	case "error":
		style = style.Foreground(lipgloss.Color("1"))
	}
	usable := max(1, w-4)
	body := strings.Split(ansi.Wrap(style.Render(current.title), usable, " "), "\n")
	body = append(body, "")
	description := strings.Split(ansi.Wrap(muted.Render(current.description), usable, " "), "\n")
	body = append(body, description[:min(3, len(description))]...)
	body = append(body, "", muted.Render(fmt.Sprintf("%d waiting  ·  %d processing", m.state.Stats.Pending, m.state.Stats.Processing)))
	for len(body) < height-3 {
		body = append(body, "")
	}
	if len(body) > height-3 {
		body = body[:max(1, height-3)]
	}
	return card("PRINT STATUS", body, w)
}
func (m *Model) statisticCards(w int) string {
	s := m.state
	label := "Processed"
	processed := s.Stats.Processed
	if s.Info.DryRun {
		label = "Simulated"
		processed = s.Stats.Simulated
	}
	labels := []string{"Received", "Pending", label, "Failed"}
	values := []uint64{s.Stats.Received, s.Stats.Pending, processed, s.Stats.Failed}
	columns := 4
	if w < 56 {
		columns = 2
	}
	cw := (w - (columns - 1)) / columns
	var cards, lines []string
	for i, title := range labels {
		value := bold.Render(ansi.Truncate(fmt.Sprint(values[i]), max(1, cw-4), "…"))
		if i == 3 && values[i] > 0 {
			value = bad.Render(value)
		} else if i == 2 && s.Info.DryRun {
			value = warning.Render(value)
		}
		content := muted.Render(ansi.Truncate(title, max(1, cw-4), "…")) + "\n" + value
		cards = append(cards, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("8")).Padding(0, 1).Width(max(1, cw)).Align(lipgloss.Center).Render(content))
		if len(cards) == columns {
			joined := cards[0]
			for _, c := range cards[1:] {
				joined = lipgloss.JoinHorizontal(lipgloss.Top, joined, " ", c)
			}
			lines = append(lines, joined)
			cards = nil
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) details() []string {
	s := m.state
	mode := "Production"
	if s.Info.DryRun {
		mode = status("Dry Run")
	}
	legacy := "disabled"
	if s.Info.Legacy {
		legacy = "enabled"
	}
	fields := []field{{"Device name", s.Info.DeviceName}, {"Full Device ID", s.Info.DeviceID}, {"MQTT Client ID", s.Info.ClientID}, {"Running mode", mode}, {"Application version", s.Info.Version}, {"Broker URL", s.Info.BrokerURL}, {"Subscription topic", s.Info.Topic}, {"Transport protocol", "WSS"}, {"QoS", "1"}, {"TLS verification", "Enabled"}, {"Reconnect attempts", fmt.Sprint(s.ReconnectAttempts)}, {"Legacy compatibility", status(legacy)}, {"Server connection", status(s.MQTT)}, {"Print subscription", m.subscriptionLabel()}, {"Printer status", status(s.Printer)}, {"Device pairing", status(s.Pairing)}, {"Paired browsers", m.pairedBrowserCount()}, {"Last pairing check", m.pairingCheckTime()}, {"Last heartbeat", m.heartbeatAge()}, {"Received jobs", fmt.Sprint(s.Stats.Received)}, {"Pending jobs", fmt.Sprint(s.Stats.Pending)}, {"Processed jobs", fmt.Sprint(s.Stats.Processed)}, {"Simulated jobs", fmt.Sprint(s.Stats.Simulated)}, {"Failed jobs", fmt.Sprint(s.Stats.Failed)}, {"Duplicate jobs", fmt.Sprint(s.Stats.Duplicate)}, {"Active print jobs", fmt.Sprint(s.Stats.Processing)}, {"Submitted jobs", fmt.Sprint(s.Stats.Submitted)}, {"Verified prints", fmt.Sprint(s.Stats.Verified)}, {"Uncertain outcomes", fmt.Sprint(s.Stats.Uncertain)}, {"Detailed log file", s.Info.LogPath}}
	settingsSource := "Environment / XML / defaults"
	if s.PrinterSettingsSaved {
		settingsSource = "Saved locally"
	}
	fields = append(fields, field{"Configured printer", s.PrinterSettings.PrinterName}, field{"Paper width (characters)", fmt.Sprint(s.PrinterSettings.PaperWidth)}, field{"OFFSITE (stored only)", fmt.Sprint(s.PrinterSettings.Offsite)}, field{"Printer settings source", settingsSource})
	body := rows(fields, max(1, m.innerWidth()-4))
	body = append(body, "", muted.Render("Counters are for this run; pending includes recovered jobs."), muted.Render("Spooler submission does not verify physical printing."))
	return strings.Split(card("DEVICE DETAILS", body, m.innerWidth()), "\n")
}
func (m *Model) logs() []string {
	width := m.innerWidth()
	lines := []string{bold.Render("DETAILED LOGS"), muted.Render("Latest 200 entries · full JSON history in rotating log files"), ""}
	if len(m.state.Logs) == 0 {
		return append(lines, muted.Render("No log entries yet"))
	}
	for _, e := range m.state.Logs {
		prefix := e.Timestamp.Local().Format("2006-01-02 15:04:05") + " " + strings.ToUpper(e.Level) + "  "
		line := activityStyle(e).Render(prefix) + e.Message
		lines = append(lines, strings.Split(ansi.Wrap(line, max(1, width), " /"), "\n")...)
	}
	return lines
}
func (m *Model) heartbeatAge() string {
	if m.state.LastHeartbeat.IsZero() {
		return status("never")
	}
	age := max(time.Duration(0), m.now.Sub(m.state.LastHeartbeat))
	return m.state.LastHeartbeat.Local().Format("15:04:05") + " (" + duration(age) + " ago)"
}
func duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	seconds := int64(d.Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh %02dm", seconds/3600, seconds/60%60)
}
