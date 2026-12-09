# Printer discovery and status

Printer Settings (**P**) uses native Windows `EnumPrintersW`, level 2, with `PRINTER_ENUM_LOCAL | PRINTER_ENUM_CONNECTIONS`. Metadata includes exact queue name, driver, port and status. `GetDefaultPrinterW` adds an optional default marker. Local/connected virtual printers are listed too. Neither discovery nor the default marker selects a queue automatically. Queues are enumerated for the Windows account running the agent; services may see different connections/defaults from an interactive user.

The existing dropdown uses Enter and arrows, **R** refresh, **Ctrl+S** save and Esc back. Scanning, empty lists, unsupported platforms and discovery errors are shown explicitly. A saved queue absent from a successful scan stays visible as **Not Installed**. A failed scan does not claim that a saved queue is missing. Late scan results are discarded after a new settings session starts.

Saving validates the selected queue with `OpenPrinterW` before writing `printer_settings` in the existing state file. Failed validation never replaces the previous profile. Exact queue names, including Unicode and boundary spaces, survive persistence. Legacy env/XML and saved profiles still load even if the queue has disappeared. New installations have no assumed printer model. Width/OFFSITE defaults remain 42/8. Saved changes apply to new print/test jobs without restarting; the existing renderer and RAW submission path are retained. Discoverability does not establish that a queue supports the existing ESC/POS invoice bytes.

`OpenPrinterW` opens a separate status handle. `GetPrinterW` level 6 reads `PRINTER_INFO_6.dwStatus`; a bounded level 2 query is the fallback. Failed or incomplete replies produce `unknown`. All successfully opened handles are closed when their calls finish. Polls write no printer bytes and never reuse invoice handles.

| Status | Meaning |
| --- | --- |
| `not_configured` | No queue selected; open P to select one |
| `not_installed` | OpenPrinterW returned ERROR_INVALID_PRINTER_NAME; select an installed queue in P |
| `ready` | Valid status reply with zero flags; queue reports no blocking condition |
| `paper_out`, `paper_jam` | Reported paper failure |
| `error` | Error, cover open, intervention, manual feed, toner low/empty, deletion or other blocking condition |
| `offline` | Offline or unavailable |
| `paused` | Queue paused |
| `printing` | Driver reports printing, without higher priority faults |
| `unknown` | Access denied, spooler unavailable, API failure, incomplete reply, server unknown, unclassified flags, timeout or unsupported platform |

Paper faults and general errors take precedence over offline/paused, then printing. Nonzero flags that do not establish one of these conditions remain unknown. A zero mask is queue readiness only: drivers may keep reporting zero after a USB printer is unplugged. Neither successful OpenPrinterW nor successful job submission proves physical output. Driver information remains authoritative and may be incomplete.

Status is polled at startup and every five seconds after completion, plus profile saves and manual Reconnect. Cached snapshots keep UI/MQTT independent of native calls. One status probe runs at a time. After ten seconds it reports unknown while the same native call remains pending. Discovery and validation share a separate single-call gate and a ten-second caller deadline. A blocked native call cannot be cancelled; additional catalog requests return a busy error until it finishes. Late validation never saves a profile. Shutdown need not wait for stuck native work, except a pending settings save waits at most its validation deadline before persistence starts. Handles close on return or are reclaimed at process exit.

The monitor receives observations to keep the dashboard consistent after selection changes. Logs record initial diagnostics and status transitions, including previous/current status, queue and source/error. Identical states do not create repeated log entries even when raw flags change. Fault transitions are warnings. Discovery and selection actions use the existing bounded logger.

MQTT keeps the existing `gmv/printer/<device-id>/heartbeat` topic and payload fields, including separate `mqtt_connected` and `printer_status`. The status vocabulary now uses `ready` instead of `idle (spooler)`; consumers matching the old value must accept `ready`. State changes wake the heartbeat worker through a capacity-one channel; rapid updates are coalesced and change-triggered publishes are limited to one per second. Periodic heartbeat, pairing, device identity, invoice topics and acknowledgements are unchanged. No driver call runs in MQTT callbacks or the heartbeat worker.

On macOS/Linux discovery is explicitly unsupported and never supplies dummy printers. Dry-run invoices and test pages still render without physical output. Automatic status polling is disabled in dry-run; Windows discovery and explicit save validation may still read the spooler when the settings menu is used.

Automated coverage includes pointer-width decoding (32/64 bit), Unicode/spaces, metadata, invalid buffers, empty/error enumeration, resizing, stuck scans, validation rejection before writes, restart persistence, status priority/incomplete replies, refresh/empty/error UI states, stale scan rejection, dry-run and WSS MQTT heartbeat on printer failure.

Windows hardware acceptance remains required: one/many/no installed queues; custom/Unicode names; add/delete while running; USB disconnect/reconnect; stopped/restarted Print Spooler; access denied; drivers without status support; switching queues and test printing without restart; virtual printer behavior; MQTT heartbeat during each fault. Run under the actual cashier/service account. Cross-compilation does not execute Winspool or prove physical printing.

References: [EnumPrinters](https://learn.microsoft.com/en-us/windows/win32/printdocs/enumprinters), [GetDefaultPrinter](https://learn.microsoft.com/en-us/windows/win32/printdocs/getdefaultprinter), [GetPrinter](https://learn.microsoft.com/en-us/windows/win32/printdocs/getprinter), [OpenPrinter](https://learn.microsoft.com/en-us/windows/win32/printdocs/openprinter).

## Implementation file inventory (9 December 2026)

Created:
- `infrastructure/spooler/discovery.go` — bounded catalog and validation calls.
- `infrastructure/spooler/discovery_buffer.go` — bounded enumeration retries and safe 32/64-bit buffer decoding.
- `infrastructure/spooler/discovery_windows.go` — EnumPrintersW, GetDefaultPrinterW and queue validation.
- `infrastructure/spooler/discovery_other.go` — explicit unsupported-platform adapter.
- `infrastructure/spooler/discovery_test.go` — portable discovery/validation/error tests.
- `docs/superpowers/plans/2026-12-09-printer-discovery.md` — implementation plan.

Modified:
- `domain/printer_settings.go` — metadata and initial/unconfigured settings validation.
- `application/printersettings.go`, `application/printersettings_test.go` — validate before write; exact names and rejected-save regression tests.
- `cmd/printer/main.go` — catalog wiring, discovery/selection logging and heartbeat change notifications.
- `infrastructure/config/settings.go`, `infrastructure/config/settings_test.go` — remove implicit model-specific selection; retain legacy inputs.
- `infrastructure/localstate/printer_settings.go` — persist exact queue name.
- `infrastructure/spooler/status.go`, `status_windows.go`, `status_other.go`, `status_test.go` — status mapping, empty selection, native errors and coalesced change signals.
- `infrastructure/spooler/status_query.go`, `status_query_test.go` — reject incomplete driver replies.
- `infrastructure/spooler/test_print.go`, `test_print_test.go` — unconfigured dry-run page rendering.
- `infrastructure/mqttclient/mqtt.go`, `mqtt_test.go` — change-triggered existing heartbeat and WSS broker regression test.
- `internal/monitor/monitor.go`, `monitor_test.go` — transition logging/deduplication and warning levels.
- `internal/ui/printer_settings.go`, `printer_settings_test.go` — dynamic dropdown and discovery states/tests.
- `internal/ui/model.go`, `internal/ui/styles.go` — asynchronous discovery messages, save feedback and not_configured styling.
- `README.md`, `docs/printer-status.md` — configuration, status semantics, limitations and acceptance checks.

## Verification performed

- `go test -race -count=1 ./...`: 176 tests passed across 14 packages on macOS, including CLI dry-run startup/shutdown and local TLS/WebSocket MQTT tests.
- `go vet ./...`: passed.
- Windows amd64 `go vet ./...`: passed.
- Native macOS build; Linux amd64 and Windows amd64/386 cross-builds: passed.
- Windows amd64 spooler tests compiled using `go test -c`; they were not executed on Windows.
- `git diff --check`: passed.
- No physical Windows driver, spooler service or printer was exercised in this macOS workspace.

Independent code review found a completion/deadline race in catalog validation. A regression reproduced late success before the fix; the completion branch now rechecks cancellation before permitting persistence. A separate regression rejects late unconfigured status events after a queue is selected.
