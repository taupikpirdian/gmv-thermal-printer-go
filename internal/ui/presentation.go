package ui

import (
	"fmt"
	"strings"
	"time"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/monitor"
)

type printState struct{ title, description, tone string }

func displayVersion(version string) string {
	if strings.HasPrefix(version, "v") {
		return version
	}
	return "v" + version
}

func (m *Model) printPresentation() printState {
	s := m.state
	if m.stopping || s.Stopping {
		return printState{"Shutting down...", "Waiting for active services to finish.", "warning"}
	}
	if m.testPrinting {
		return printState{"Test print requested...", "Waiting for the printer to accept the test page.", "warning"}
	}
	if s.Stats.Processing > 0 {
		if s.PrintPhase == domain.JobSubmitting && !s.Info.DryRun {
			return printState{"Sending to printer...", "Submitting the prepared invoice to the printer.", "warning"}
		}
		description := "Preparing the invoice for printing."
		if s.Info.DryRun {
			description = "Rendering a simulation. No physical printing."
		}
		return printState{"Processing print job...", description, "warning"}
	}
	if s.PrintStatus == domain.JobFailed {
		return printState{"Printing failed", "Check the printer and open Logs for details.", "error"}
	}
	if s.PrintStatus == domain.JobUncertain {
		return printState{"Printing failed", "Output is uncertain. Check the invoice before reprinting.", "error"}
	}
	if s.MQTT != "connected" {
		if !s.HasConnected || s.MQTT == "connecting" || s.MQTT == "reconnecting" {
			return printState{"Connecting to server...", "The agent will reconnect automatically.", "warning"}
		}
		return printState{"Connection lost", "Waiting to reconnect to the GMV server.", "error"}
	}
	if s.Subscription != "active" {
		return printState{"Activating print subscription...", "Connected to the server. Waiting for print access.", "warning"}
	}
	recent := !s.PrintUpdatedAt.IsZero() && m.now.Sub(s.PrintUpdatedAt) < 10*time.Second
	if recent && (s.PrintStatus == domain.JobSubmitted || s.PrintStatus == domain.JobSuccess) {
		if s.Info.DryRun {
			return printState{"Print simulation completed", "Invoice rendered. No data was sent to a printer.", "warning"}
		}
		if s.PrintStatus == domain.JobSuccess {
			return printState{"Printing verified", "The printer adapter confirmed physical output.", "success"}
		}
		return printState{"Print job submitted", "Sent to the spooler. Physical printing is not verified.", "success"}
	}
	description := "Print jobs for this device will appear here."
	if s.Info.DryRun {
		description = "Dry Run is active. No physical printing."
	}
	return printState{"Waiting for print jobs", description, "neutral"}
}

func shortID(id string) string {
	if len(id) <= 16 {
		return id
	}
	return id[:8] + "…" + id[len(id)-4:]
}
func (m *Model) connectionLabel() string {
	switch m.state.MQTT {
	case "connected":
		return "ONLINE"
	case "connecting", "reconnecting":
		return "RECONNECTING"
	default:
		return "OFFLINE"
	}
}

func simpleActivity(message string) string {
	exact := map[string]string{
		"Device subscription active (QoS 1)":                      "Print subscription activated",
		"MQTT connected; awaiting subscription":                   "Connected to GMV server",
		"MQTT disconnected":                                       "Connection lost",
		"Connecting to MQTT broker":                               "Connecting to GMV server",
		"Print job received and queued":                           "Print job received",
		"Print job processing":                                    "Processing a print job",
		"Sending invoice to printer":                              "Sending to printer",
		"Submitted to spooler; physical output unverified":        "Print job submitted",
		"Dry run rendered; no physical printing":                  "Print simulation completed",
		"Dry run completed; no physical printing":                 "Print simulation completed",
		"Print job failed before submission":                      "Printing failed",
		"Print outcome uncertain; manual reconciliation required": "Print outcome uncertain — check the invoice",
		"Duplicate job ignored; no reprint":                       "Duplicate print request ignored",
		"Invalid print command rejected":                          "Print request could not be accepted",
		"Graceful shutdown requested; waiting for services":       "Shutting down Print Agent",
	}
	if value, ok := exact[message]; ok {
		return value
	}
	if strings.HasPrefix(message, "Browser pairing checked") {
		return "Device pairing updated"
	}
	if strings.HasPrefix(message, "Print Agent started") {
		return "Print Agent started"
	}
	if strings.HasPrefix(message, "MQTT unavailable;") {
		return "Reconnecting to GMV server"
	}
	return message
}
func (m *Model) recentActivity() []monitor.Entry {
	out := make([]monitor.Entry, 0, 5)
	for i := len(m.state.Activity) - 1; i >= 0 && len(out) < 5; i-- {
		entry := m.state.Activity[i]
		if strings.HasPrefix(entry.Message, "Legacy compatibility") {
			continue
		}
		entry.Message = simpleActivity(entry.Message)
		out = append(out, entry)
	}
	return out
}

func (m *Model) pairedBrowserCount() string {
	if !m.state.PairingKnown {
		return "unknown"
	}
	count := fmt.Sprint(m.state.PairedBrowsers)
	if m.state.PairingStale {
		count += " (stale)"
	}
	return count
}

func (m *Model) pairingCheckTime() string {
	if !m.state.PairingKnown {
		return "never"
	}
	return m.state.PairingCheckedAt.UTC().Format(time.RFC3339)
}

func (m *Model) subscriptionLabel() string {
	if m.state.Subscription != "active" {
		return status("loading...")
	}
	return status("active")
}
