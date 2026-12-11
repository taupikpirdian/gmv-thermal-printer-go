//go:build windows

// The installer is built by scripts/build_windows_installer.sh. Credentials are
// collected by the embedded wizard, never included in the embedded payload.
package main

import (
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed install.ps1 uninstall.ps1 payload
var files embed.FS

var version = "v1.0.0"

func main() {
	if err := install(); err != nil {
		title, _ := windows.UTF16PtrFromString("Garuda Print Agent Setup")
		message, _ := windows.UTF16PtrFromString("Instalasi gagal.\n\n" + err.Error())
		windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(
			0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
		os.Exit(1)
	}
}

func install() error {
	dir, err := os.MkdirTemp("", "garuda-setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for target, source := range map[string]string{
		"garuda-print-agent.exe": "payload/garuda-print-agent.exe",
		"install.ps1":            "install.ps1",
		"uninstall.ps1":          "uninstall.ps1",
		"app.ico":                "payload/app.ico",
	} {
		data, err := files.ReadFile(source)
		if err != nil {
			return fmt.Errorf("installer payload missing; rebuild using scripts/build_windows_installer.sh: %w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, target), data, 0600); err != nil {
			return err
		}
	}
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	powershell := filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA",
		"-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, "install.ps1"),
		"-PayloadPath", dir, "-Version", version)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	// Keep command output out of logs; a script error could include user input.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("wizard instalasi tidak selesai (%v). Windows PowerShell dan Windows Forms harus tersedia", err)
	}
	return nil
}
