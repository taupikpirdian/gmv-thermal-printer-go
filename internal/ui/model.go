// Package ui is a read-only runtime dashboard with explicit service controls.
package ui

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"other/go-printer-termal/domain"
	"other/go-printer-termal/internal/clipboard"
	"other/go-printer-termal/internal/monitor"
)

type Controls interface {
	Reconnect()
	Shutdown()
}
type Source interface {
	Snapshot() monitor.Snapshot
	Changes() <-chan struct{}
}
type page int

const (
	dashboardPage page = iota
	detailsPage
	logsPage
	printerSettingsPage
)

type changedMsg struct{}
type stoppedMsg struct{}
type tickMsg time.Time

type Model struct {
	ctx                            context.Context
	source                         Source
	controls                       Controls
	finished                       <-chan struct{}
	state                          monitor.Snapshot
	width, height                  int
	page                           page
	scroll                         int
	followLogs                     bool
	now                            time.Time
	stopping                       bool
	printerForm                    printerForm
	discoverySeq                   uint64
	quitAfterSave                  bool
	copyClipboard                  func(context.Context, string) error
	copying, copyWarning           bool
	copyNotice                     string
	copyUntil                      time.Time
	testPrinting, testPrintWarning bool
	testPrintNotice                string
	testPrintUntil                 time.Time
	hideWindow                     func()
}

func New(ctx context.Context, source Source, controls Controls, finished <-chan struct{}) *Model {
	return &Model{ctx: ctx, source: source, controls: controls, finished: finished, state: source.Snapshot(), width: 80, height: 24, now: time.Now(), followLogs: true, copyClipboard: clipboard.Write}
}
func (m *Model) wait() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return stoppedMsg{}
		case <-m.finished:
			return stoppedMsg{}
		case <-m.source.Changes():
			return changedMsg{}
		}
	}
}
func tick() tea.Cmd            { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }
func (m *Model) Init() tea.Cmd { return tea.Batch(m.wait(), tick()) }
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(1, msg.Width)
		m.height = max(1, msg.Height)
		m.ensurePrinterFieldVisible()
	case changedMsg:
		m.state = m.source.Snapshot()
		return m, m.wait()
	case tickMsg:
		m.now = time.Time(msg)
		m.state = m.source.Snapshot()
		return m, tick()
	case stoppedMsg:
		return m, tea.Quit
	case testPrintedMsg:
		m.testPrintResult(msg)
	case pairingCopiedMsg:
		return m, m.pairingCopyResult(msg)
	case printersDiscoveredMsg:
		m.printersDiscovered(msg)
	case printerSavedMsg:
		m.printerForm.saving = false
		m.printerForm.warning = false
		if errors.Is(msg.err, domain.ErrCommitUncertain) {
			m.printerForm.failed = false
			m.printerForm.warning = true
			m.printerForm.message = "Applied. Local save unconfirmed; verify after restart."
			m.printerForm.currentName = m.printerForm.values[0]
			m.state = m.source.Snapshot()
		} else if msg.err != nil {
			m.printerForm.failed = true
			m.printerForm.message = "Could not save. Previous settings remain active. " + msg.err.Error()
		} else {
			m.printerForm.failed = false
			m.printerForm.message = "Saved locally. Applies to the next print job."
			m.printerForm.currentName = m.printerForm.values[0]
			m.state = m.source.Snapshot()
		}
		if m.quitAfterSave && !m.stopping {
			m.stopping = true
			m.controls.Shutdown()
		}
	case tea.PasteMsg:
		if m.page == printerSettingsPage {
			m.insertPrinterText(msg.Content)
		}
	case tea.KeyPressMsg:
		if m.page == printerSettingsPage {
			return m, m.printerKey(msg)
		}
		switch strings.ToLower(msg.String()) {
		case "t":
			return m, m.startTestPrint()
		case "c":
			return m, m.copyPairingData()
		case "p":
			if !m.stopping && !m.state.Stopping {
				return m, m.openPrinterSettings()
			}
		case "q", "ctrl+c":
			if m.hideWindow != nil {
				m.hideWindow()
				return m, nil
			}
			if !m.stopping {
				m.stopping = true
				m.controls.Shutdown()
				m.state = m.source.Snapshot()
			}
		case "r":
			if !m.stopping && !m.state.Stopping {
				m.controls.Reconnect()
			}
		case "d":
			m.page = detailsPage
			m.scroll = 0
		case "l":
			m.page = logsPage
			m.followLogs = true
			m.scroll = 0
		case "esc", "b":
			m.page = dashboardPage
			m.scroll = 0
		case "up", "k", "pgup":
			step := 1
			if msg.String() == "pgup" {
				step = max(1, m.height-8)
			}
			if m.page == logsPage && m.followLogs {
				m.scroll = m.maxScroll()
				m.followLogs = false
			}
			m.scroll = max(0, m.scroll-step)
		case "down", "j", "pgdown":
			step := 1
			if msg.String() == "pgdown" {
				step = max(1, m.height-8)
			}
			m.scroll = min(m.maxScroll(), m.scroll+step)
			if m.page == logsPage && m.scroll == m.maxScroll() {
				m.followLogs = true
			}
		case "home":
			m.scroll = 0
			m.followLogs = false
		case "end":
			m.scroll = m.maxScroll()
			if m.page == logsPage {
				m.followLogs = true
			}
		}
	}
	return m, nil
}
func Interactive(input, output *os.File) bool {
	return input != nil && output != nil && os.Getenv("TERM") != "dumb" && term.IsTerminal(input.Fd()) && term.IsTerminal(output.Fd())
}
func Run(model *Model) error {
	_, err := tea.NewProgram(model, tea.WithoutSignalHandler(), tea.WithFPS(15)).Run()
	return err
}
