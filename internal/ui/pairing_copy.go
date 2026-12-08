package ui

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"other/go-printer-termal/application/pairing"
)

type pairingCopiedMsg struct {
	err          error
	terminalData string
}

func (m *Model) copyPairingData() tea.Cmd {
	if m.copying || m.stopping || m.state.Stopping {
		return nil
	}
	info := m.source.Snapshot().Info
	if info.DeviceID == "" {
		m.copyNotice = "Device identity unavailable. Open Details."
		m.copyWarning = true
		m.copyUntil = time.Now().Add(6 * time.Second)
		return nil
	}
	// Reuse the agreed request schema instead of exporting the runtime snapshot.
	payload := pairing.CodeRequest{DeviceID: info.DeviceID, DeviceName: info.DeviceName, Hostname: info.Hostname, AppVersion: info.Version}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil || len(data) > 64*1024 {
		m.copyNotice = "Device identity could not be copied."
		m.copyWarning = true
		m.copyUntil = time.Now().Add(6 * time.Second)
		return nil
	}
	m.copying = true
	m.copyNotice = "Copying pairing data..."
	m.copyWarning = false
	writer := m.copyClipboard
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 4*time.Second)
		defer cancel()
		var err error
		if writer == nil {
			err = errors.New("clipboard unavailable")
		} else {
			err = writer(ctx, string(data))
		}
		if err != nil && m.ctx.Err() == nil {
			return pairingCopiedMsg{err: err, terminalData: string(data)}
		}
		return pairingCopiedMsg{err: err}
	}
}

func (m *Model) pairingCopyResult(result pairingCopiedMsg) tea.Cmd {
	m.copying = false
	m.copyUntil = time.Now().Add(7 * time.Second)
	if result.terminalData != "" {
		m.copyWarning = true
		m.copyNotice = "Copy requested via terminal; paste in website to verify."
		return tea.SetClipboard(result.terminalData)
	}
	if result.err != nil {
		m.copyWarning = true
		m.copyNotice = "Clipboard unavailable. Open Details to copy Device ID."
		return nil
	}
	m.copyWarning = false
	m.copyNotice = "Copied pairing data. Paste it into the website."
	return nil
}
