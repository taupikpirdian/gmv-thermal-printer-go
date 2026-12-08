package clipboard

import (
	"context"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func writeNative(ctx context.Context, text string) error {
	directory, err := windows.GetSystemDirectory()
	if err != nil {
		return ErrUnavailable
	}
	executable := filepath.Join(directory, "WindowsPowerShell", "v1.0", "powershell.exe")
	// Source is constant. All device metadata is passed as UTF-8 stdin, never code.
	script := `$ErrorActionPreference='Stop'; [Console]::InputEncoding=[System.Text.UTF8Encoding]::new($false); $value=[Console]::In.ReadToEnd(); Set-Clipboard -Value $value`
	cmd := exec.CommandContext(ctx, executable, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return ErrUnavailable
	}
	return nil
}
