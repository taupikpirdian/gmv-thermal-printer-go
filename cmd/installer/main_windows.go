//go:build windows

// The installer is built by scripts/build_windows_installer.sh. Credentials are
// collected by the embedded wizard, never included in the embedded payload.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed install.ps1 uninstall.ps1 startup.ps1 payload
var files embed.FS

var version = "v1.0.0"

func main() {
	if relaunched, err := launchAsDesktopUser(); err != nil {
		showInstallerError(err, "")
		os.Exit(1)
	} else if relaunched {
		return
	}
	logDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "GarudaPrintAgent")
	logPath := filepath.Join(logDir, "installer.log")
	err := os.MkdirAll(logDir, 0700)
	if err == nil {
		var log *os.File
		log, err = os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			log.Close()
			err = install(logPath)
		}
	}
	if err != nil {
		showInstallerError(err, logPath)
		os.Exit(1)
	}
}

func showInstallerError(err error, logPath string) {
	text := "Instalasi gagal.\n\n" + err.Error()
	if logPath != "" {
		text += "\n\nLog: " + logPath
	}
	title, _ := windows.UTF16PtrFromString("Garuda Print Agent Setup")
	message, _ := windows.UTF16PtrFromString(text)
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10|0x10000|0x40000)
}

func install(logPath string) error {
	stage := func(name string) {
		log, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			fmt.Fprintf(log, "%s stage=%s\n", time.Now().Format(time.RFC3339), name)
			log.Close()
		}
	}
	stage("bootstrap-start")
	dir, err := os.MkdirTemp("", "garuda-setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	stage("extracting-payload")
	for target, source := range map[string]string{
		"garuda-print-agent.exe": "payload/garuda-print-agent.exe",
		"install.ps1":            "install.ps1",
		"uninstall.ps1":          "uninstall.ps1",
		"startup.ps1":            "startup.ps1",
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
	stage("payload-ready")
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	powershell := filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := wizardCommand(context.Background(), powershell, dir, logPath)
	stage("powershell-starting")
	if err := cmd.Start(); err != nil {
		stage("powershell-start-failed")
		return fmt.Errorf("tidak dapat menjalankan Windows PowerShell: %w", err)
	}
	// Only fixed stage names and error types/line numbers are logged by the wizard.
	// Raw stdout/stderr is discarded because errors can contain entered credentials.
	if err := cmd.Wait(); err != nil {
		stage("powershell-failed")
		return fmt.Errorf("wizard instalasi berhenti (%v); lihat tahap terakhir di log", err)
	}
	status, err := os.ReadFile(logPath)
	if err != nil {
		return err
	}
	if !strings.Contains(string(status), "stage=form-shown") || !strings.Contains(string(status), "stage=wizard-finished") {
		stage("wizard-incomplete")
		return fmt.Errorf("Windows PowerShell selesai tanpa menampilkan formulir; lihat log installer")
	}
	stage("bootstrap-finished")
	return nil
}

func wizardCommand(ctx context.Context, powershell, dir, logPath string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA",
		"-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, "install.ps1"),
		"-PayloadPath", dir, "-Version", version, "-StatusPath", logPath)
	// CREATE_NO_WINDOW suppresses only the PowerShell console. HideWindow sets
	// STARTUPINFO/SW_HIDE, which can also suppress the first GUI window.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}
