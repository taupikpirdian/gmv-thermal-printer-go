//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Run this on interactive Windows: it briefly opens and closes a real form.
// It catches launch options that hide the GUI together with the console.
func TestWizardLaunchDisplaysGUI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "user's folder with spaces")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const script = `
param([string]$PayloadPath, [string]$Version, [string]$StatusPath)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class Visibility {
    [DllImport("user32.dll")]
    [return: MarshalAs(UnmanagedType.Bool)]
    public static extern bool IsWindowVisible(IntPtr window);
}
'@
$Form = New-Object System.Windows.Forms.Form
$Form.Text = 'Garuda installer launch regression'
$Timer = New-Object System.Windows.Forms.Timer
$Timer.Interval = 500
$Timer.Add_Tick({
    $Timer.Stop()
    $State = if ([Visibility]::IsWindowVisible($Form.Handle)) { 'visible' } else { 'hidden' }
    [IO.File]::WriteAllText($StatusPath, $State)
    $Form.Close()
})
$Form.Add_Shown({ $Timer.Start() })
$Form.ShowDialog() | Out-Null
$Timer.Dispose()
$Form.Dispose()
`
	if err := os.WriteFile(filepath.Join(dir, "install.ps1"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	powershell := filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe")
	statusPath := filepath.Join(dir, "status.log")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := wizardCommand(ctx, powershell, dir, statusPath).CombinedOutput(); err != nil {
		t.Fatalf("wizard launch failed: %v\n%s", err, out)
	}
	status, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(status)) != "visible" {
		t.Fatal("installer launcher hid the Windows Forms window")
	}
}
