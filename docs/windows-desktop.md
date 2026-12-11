# Windows desktop, System Tray and Auto Startup

The existing Bubble Tea dashboard is hosted in a native Windows window. Its
model, layout, printer settings, ESC/POS encoder, MQTT topics/payloads and pairing
services remain the same. `golang.org/x/sys/windows` and the existing ANSI parser
are reused; there are no new Go dependencies, CGO requirements or tray DLLs.

## Window and lifecycle

- X, Alt+F4, Q and Ctrl+C hide the window and its taskbar entry. They do not cancel
  any service. The first hide requests one notification per process/session.
- The application logo remains in the notification area. Tooltip and menu status
  follow the existing runtime monitor. Double-click or Open Application restores
  the existing window. The icon is re-added after Explorer restarts.
- Exit Application requests cancellation, stops admissions/network workers and
  waits for the current invoice or test print to finish before state/logs close.
  A 15-second watchdog exits with failure if a driver/worker is stuck; it does not
  close shared state underneath that worker. A durable processing job recovers as
  uncertain on the next launch and is not automatically reprinted.
- WM_QUERYENDSESSION/WM_ENDSESSION handle shutdown/logoff. Confirmed session end
  requests service shutdown and allows up to four seconds before returning to
  Windows, whose own session termination deadline remains authoritative.
- A named mutex `Local\GMVPrintAgent.<user-SID>` is acquired before state or
  workers start. Another executable launch posts an activation message and exits
  successfully without another MQTT connection. This is independent of Task
  Scheduler's Ignore New policy. The gate applies to headless Windows agents too.
- `-headless` retains CLI/service operation without a dashboard/tray. A second
  GUI launch cannot convert that existing headless agent into a dashboard.
  macOS/Linux retain their original terminal UI and shutdown behavior.
- `-request-exit` sends the existing Windows agent a private window message and
  waits up to 20 seconds for process termination. It does not open agent state,
  initialize a printer or connect to MQTT. It works even with invalid MQTT config.

Native callbacks and GDI resources belong to one locked OS thread. The dashboard
has one bounded input channel; it reuses the existing monitor update/tick loop.
Hidden windows do not paint. Tray removal, fonts, brushes, icon handles and the
mutex are cleaned up on exit. The existing logger and bounded runtime state are
unchanged.

## Scheduled task

The existing installer adds **Run GMV Print Agent automatically when Windows
starts**, checked for a new installation. An upgrade reads the registered task's
enabled state. An installation already present without a task keeps auto startup
off. No new fields are added to `.env` or device state.

| Setting | Value |
| --- | --- |
| Task name | `GMV Print Agent` |
| Task folder | `\GMVPrintAgent-<user-SID>\` |
| Trigger | This user logs on, delay `PT30S` |
| Principal | This user's SID, `InteractiveToken`, `LeastPrivilege` |
| Action | `<install-dir>\garuda-print-agent.exe`, no arguments |
| Working directory | Actual installation directory |
| Failure restart | `PT1M`, 999 attempts |
| Execution time limit | `PT0S` (unlimited) |
| Multiple instances | Ignore New |
| Battery | Start allowed; do not stop on battery |
| Network/idle requirement | None |

`startup.ps1` uses the built-in `Schedule.Service` COM API. Registration uses
TASK_CREATE_OR_UPDATE, so upgrades change the same task's action/path. Opting out
deletes the task and its empty per-user folder. Missing tasks are harmless;
permission/service failures are reported instead of being treated as absence.
The SID folder avoids conflicts between different Windows users while retaining
the requested task name.

Before extraction, an elevated installer compares its token to the Explorer shell
of the current desktop. It relaunches the same installer with Explorer's standard
user token and environment via CreateProcessWithTokenW. This keeps AppData, HKCU,
shortcuts, task principal and printer access under the desktop account, including
when another administrator's credentials were used for elevation. No password is
collected or stored. If that handoff is blocked, installation fails clearly rather
than registering a task for the administrator. An interactive Explorer desktop and
an installer location readable by the desktop user are required.

Launch-after-install uses the task when auto startup is enabled, so Task Scheduler
owns that first agent process as well. At subsequent logons the 30-second trigger
starts a visible dashboard. MQTT keeps its existing reconnect/backoff when the
network is not yet available. Failure restart applies to the process launched by
Task Scheduler; a normal tray Exit returns zero and does not trigger a failure
restart. A manually launched agent is not supervised by Task Scheduler. In
particular, if it starts before the delayed logon task, the duplicate task launch
activates it and exits normally; Scheduler cannot restart that manual process.

Uninstall deletes the task first, then calls the installed executable with
`-request-exit`. Only after shutdown completes does it remove application files,
shortcuts, registry registration and the known application AppData folders.
Deletion/shutdown errors stop uninstall and display a useful message.

## Changed files

| Area | Files |
| --- | --- |
| Native desktop/tray/IPC/rendering | `internal/desktop/desktop.go`, `desktop_other.go`, `api_windows.go`, `host_windows.go`, `exit_windows.go`, `paint_windows.go`, `frame.go` |
| Shared application logo | `assets/icon.go` (embeds existing `app.ico`) |
| Dashboard adapter and Hide action | `internal/ui/desktop.go`, `model.go`, `printer_settings.go`, `view.go` |
| Lifecycle and shutdown deadline | `cmd/printer/main.go`, `lifecycle_test.go` |
| Existing installer integration | `cmd/installer/install.ps1`, `main_windows.go`, `uninstall.ps1` |
| User-token handoff and task helper | `cmd/installer/user_windows.go`, `startup.ps1` |
| Windows GUI build flags | `scripts/build_windows_installer.sh`, `build_with_secrets.sh` |
| Tests | `internal/desktop/desktop_test.go`, `host_windows_test.go`, `internal/ui/desktop_test.go`, `scripts/test_windows_installer.ps1`, `test_windows_startup.ps1` |
| User/developer documentation | `README.md`, this document |

## Verification on the development Mac

- 123 tests passed with the race detector across application/pairing, internal
  packages, CLI lifecycle and MQTT. Hide actions do not request shutdown; keyboard
  mapping, ANSI layout/colors, status mapping and the shutdown deadline are tested.
- Go vet passed on the host and Windows targets.
- All Windows packages and test binaries compiled using
  `GOOS=windows GOARCH=amd64 go test -exec /usr/bin/true ./...`. This checks
  compilation only; it does not execute Windows tests.
- PowerShell 7.4.6 ran `scripts/test_windows_installer.ps1`: all installer/helper
  syntax, startup-definition fixtures, nested COM error classification,
  credential serialization and configuration-migration checks passed. The
  Windows startup integration script also parsed successfully.
- The complete host suite had 183 passes and one existing invoice-render test
  failure: `TestDryRunRendersExistingInvoiceWithoutSpooler` expects the text
  `Authorized Money Changer`. No printing/receipt-rendering files were changed.
- The Windows x64 installer was rebuilt successfully. No Windows desktop,
  Task Scheduler service or physical printer is available on this Mac.

## Windows verification

Run these from a source checkout with Go and a standard interactive Windows user:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test_windows_installer.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/test_windows_startup.ps1 -Register
$env:GMV_TRAY_INTEGRATION = '1'
go test ./internal/desktop -run TestWindowsTrayWindowAndSingleInstance -count=1
Remove-Item Env:GMV_TRAY_INTEGRATION
```

The startup script uses a unique test task folder, exercises real standard-user
registration/update/removal and preference retention, then cleans up in `finally`.
The tray test opens a real window/icon, verifies X hides without an exit request,
checks duplicate activation and double-click restore, then confirms icon cleanup.
Stop any installed GMV agent before the tray test.

Before distribution, verify these on both Windows 10 and Windows 11:

1. Install checked and unchecked. Inspect the task's XML, SID, logon delay,
   standard privilege, working directory, restart count and battery settings.
2. With startup enabled, restart/login. Wait 30 seconds and confirm the existing
   dashboard is visible and the correct user's printers are available. Repeat
   without internet, then restore internet and check MQTT reconnect/subscription.
3. Hide using X, send a real invoice, check physical output, heartbeat and printer
   status. Restore via double-click, menu, Desktop/Start Menu and repeated EXE
   launches; verify one agent/connection and a single first-hide notification.
4. Terminate the **task-started** agent using `taskkill /F /PID <pid>` in a test
   setup with no active invoice. Confirm failure restart after one minute. Then
   use tray Exit; confirm exit status zero and no failure restart.
5. Test on battery, then upgrade with startup enabled and disabled. Confirm one
   task, updated action path and unchanged MQTT/Device ID/pairing/printer state.
6. Run the installer elevated using both the same account and another admin's
   credentials. Confirm the final installer, installation paths and task SID
   belong to the original desktop user, and RunLevel remains LeastPrivilege.
7. Uninstall while the agent is hidden or printing. Confirm graceful shutdown,
   task deletion, AppData deletion and no automatic startup on the next logon.
8. Test Windows logoff/shutdown, Explorer restart, high DPI, non-ASCII/space-containing
   paths, notification suppression/Focus Assist, and printer-driver hangs.

Task Scheduler can be disabled or restricted by organizational policy; those
failures are surfaced by the installer. Windows notification settings can suppress
the first-hide notification or place the tray icon in the overflow area.

## Platform references

- [Console control handlers](https://learn.microsoft.com/en-us/windows/console/setconsolectrlhandler)
  explain why an application's own window is needed for reliable close-to-tray.
- [Notification area](https://learn.microsoft.com/en-us/windows/win32/shell/notification-area)
  and [session shutdown](https://learn.microsoft.com/en-us/windows/win32/shutdown/wm-queryendsession)
  describe the native Windows integration.
- [Task settings](https://learn.microsoft.com/en-us/windows/win32/taskschd/tasksettings)
  and [task security contexts](https://learn.microsoft.com/en-us/windows/win32/taskschd/security-contexts-for-running-tasks)
  describe scheduling and InteractiveToken behavior.
- [CreateProcessWithTokenW](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-createprocesswithtokenw)
  documents the token/environment handoff and required administrator privilege.
