package ui

import (
	"context"
	"io"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"other/go-printer-termal/internal/desktop"
)

// desktopModel reuses the existing dashboard and controls with a native window
// as its display/input device. The model, commands and workers stay unchanged.
type desktopModel struct {
	*Model
	host *desktop.Host
}

func (m *desktopModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.Model.Update(msg)
	return m, cmd
}
func (m *desktopModel) View() tea.View {
	view := m.Model.View()
	s := m.source.Snapshot()
	m.host.Present(view.Content, desktop.Status{MQTT: s.MQTT, Printer: s.Printer})
	return view
}

func RunDesktop(model *Model, host *desktop.Host) error {
	model.hideWindow = host.Hide
	w, h := host.Size()
	p := tea.NewProgram(&desktopModel{Model: model, host: host}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithWindowSize(w, h))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-host.Events():
				if event.Width > 0 {
					p.Send(tea.WindowSizeMsg{Width: event.Width, Height: event.Height})
				} else {
					p.Send(desktopKey(event))
				}
			}
		}
	}()
	_, err := p.Run()
	return err
}

func desktopKey(event desktop.Event) tea.Msg {
	if event.Text != "" {
		code, _ := utf8.DecodeRuneInString(event.Text)
		return tea.KeyPressMsg{Code: code, Text: event.Text}
	}
	mod := tea.KeyMod(0)
	key := event.Key
	if strings.HasPrefix(key, "ctrl+") {
		mod = tea.ModCtrl
		key = strings.TrimPrefix(key, "ctrl+")
	}
	if strings.HasPrefix(key, "shift+") {
		mod = tea.ModShift
		key = strings.TrimPrefix(key, "shift+")
	}
	codes := map[string]rune{"backspace": tea.KeyBackspace, "tab": tea.KeyTab, "enter": tea.KeyEnter, "esc": tea.KeyEscape, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "end": tea.KeyEnd, "home": tea.KeyHome, "left": tea.KeyLeft, "up": tea.KeyUp, "right": tea.KeyRight, "down": tea.KeyDown, "delete": tea.KeyDelete}
	code, ok := codes[key]
	if !ok {
		code, _ = utf8.DecodeRuneInString(key)
	}
	return tea.KeyPressMsg{Code: code, Mod: mod}
}
