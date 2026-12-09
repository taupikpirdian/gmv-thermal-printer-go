package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"other/go-printer-termal/internal/monitor"
)

var (
	muted   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	good    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	working = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	warning = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	bad     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	bold    = lipgloss.NewStyle().Bold(true)
)

func status(text string) string {
	if text == "checking" {
		text = "loading..."
	}
	if text == "reconnecting" {
		text = "reconnecting..."
	}
	switch strings.ToLower(text) {
	case "connected", "active", "online", "ready", "paired", "success", "idle (spooler)":
		return good.Render(text)
	case "printing", "busy", "initializing":
		return working.Render(text)
	case "loading...", "connecting", "reconnecting", "reconnecting...", "stopping", "dry run", "enabled", "code_ready", "paused", "waiting", "manual_feed", "power_save", "toner_low":
		return warning.Render(text)
	case "disconnected", "offline", "failed", "error", "uncertain", "paper_out", "paper_jam", "cover_open", "not_installed", "not_configured", "access_denied":
		return bad.Render(text)
	case "unknown", "unavailable", "inactive", "unpaired", "disabled", "never":
		return muted.Render(text)
	}
	return text
}
func activityStyle(e monitor.Entry) lipgloss.Style {
	switch e.Level {
	case "error":
		return bad
	case "warn":
		return warning
	}
	for _, prefix := range []string{"MQTT connected", "Device subscription active", "Submitted to spooler", "Physical printing verified", "Connected to GMV server", "Print subscription activated", "Print job submitted"} {
		if strings.HasPrefix(e.Message, prefix) {
			return good
		}
	}
	return muted
}

func shortcuts(width int) string {
	key := lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("8")).Foreground(lipgloss.Color("15")).Padding(0, 1)
	options := []string{
		key.Render("R") + " Reconnect   " + key.Render("D") + " Details   " + key.Render("L") + " Logs   " + key.Render("P") + " Printer   " + key.Render("T") + " Test Print   " + key.Render("C") + " Copy   " + key.Render("Q") + " Quit",
		"R Reconnect  D Details  L Logs  P Printer  T Test Print  C Copy  Q Quit",
		"R Reconnect  D Details  L Logs  P  T Test  C Copy  Q Quit",
		"Q Quit  C Copy  T Test P R D L",
		"Q Quit  C T Test P R D L",
		"Q Quit T Test C P",
	}
	for _, option := range options {
		if ansi.StringWidth(option) <= width {
			return option
		}
	}
	return "Q C"
}

type field struct{ label, value string }

func rows(fields []field, width int) []string {
	var out []string
	for _, f := range fields {
		value := f.value
		if value == "" {
			value = "—"
		}
		line := muted.Render(f.label+": ") + value
		out = append(out, strings.Split(ansi.Wrap(line, max(1, width), " /"), "\n")...)
	}
	return out
}
func card(title string, body []string, width int) string {
	width = max(8, width)
	content := bold.Render(title) + "\n" + strings.Join(body, "\n")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("8")).Padding(0, 1).Width(width).Render(content)
}
