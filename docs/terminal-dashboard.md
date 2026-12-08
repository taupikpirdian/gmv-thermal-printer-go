# Realtime terminal dashboard

## Architecture

The existing print worker, durable state and MQTT supervisor remain the service owners. Invoice layout, ESC/POS commands, identity storage, device topics, deduplication, acknowledgements and heartbeats are unchanged. No broker, backend or pairing API configuration is modified by this UI change.

`domain/runtime.go` defines payload-free observation events. `JobProcessor` emits events after durable admission/status changes; MQTT emits actual connect, successful QoS 1 SUBACK, disconnect, retry and confirmed heartbeat events. A per-session observation gate serializes MQTT transitions and suppresses late loss callbacks from expired sessions. The UI never infers readiness from an optimistic connect request or from parsing log strings.

`internal/monitor` reduces those events under a short memory-only mutex, makes independent snapshots and coalesces change notifications in a single-slot channel. Producers do not render, write logs to disk, wait on Bubble Tea or send on a blocking consumer channel. Queue deltas remain correct even if a worker observes a persisted admission before its producer emits the corresponding event. Only log delivery may be dropped under overload; operational counters are updated synchronously and are not dropped.

`internal/ui` subscribes to change notifications and refreshes uptime/heartbeat age once per second. Bubble Tea's incremental renderer is capped at 15 FPS. Lip Gloss supplies consistent borders and restrained status colors. At 76+ content columns, the main print status and concise device status use equal-height side-by-side panels; smaller terminals stack them. Four numeric statistics use one row at 56+ content columns and two rows below that. Short terminals scroll the body while keeping the header and shortcuts visible; large terminals are not padded with blank rows. Device details and logs are views of the same state: opening them does not suspend a worker or create another MQTT connection.

`R` calls the existing nonblocking `Agent.Reconnect` request. `Q` cancels the shared service context through a once-only shutdown control. The UI stays up until both service workers finish, and the terminal is restored when Bubble Tea exits. Unexpected UI errors also cancel and wait for services before closing durable state. Headless execution uses the same service coordinator without running Bubble Tea.

## State and statistics

- Connection and subscription are separate. Transport CONNECT yields connected/inactive; only successful QoS 1 SUBACK yields active. Disconnect clears the subscription immediately. A delayed callback from an old session cannot overwrite a new session.
- Reconnect attempts count actual connection attempts after the first, including manual requests that lead to a new attempt.
- Printer and pairing start from the actual adapter/service snapshots. On Windows, a separate status worker queries the selected printer through Winspool at startup and every five seconds. Reconnect and printer profile saves request an immediate refresh. Driver observations never imply verified physical output; zero flags display idle (spooler). Dry run and unsupported platforms report unknown. Pairing is checked through WEB_URL when PRINTER_AGENT_API_KEY is configured; successful counts determine paired/unpaired, and lookup failures retain the last count as stale. Without configuration it remains unavailable.
- Last heartbeat advances only after its QoS 1 publish is confirmed. Routine heartbeat events do not add activity or detailed log entries.
- Received, processed, failed and duplicate counts describe this process run. Pending includes jobs recovered from earlier runs. Failed includes `uncertain`; the detail view exposes that count. Dry-run submitted/success outcomes are counted as simulations, never verified printing.
- Recent Activity displays at most five simple timestamped summaries, newest first; fewer rows fit short terminals. The monitor still retains eight source summaries and 200 detailed records. Technical startup metadata and job correlation IDs are retained in detailed logs instead of crowding the dashboard.

## Operational presentation

The header displays ONLINE, OFFLINE or RECONNECTING with version, uptime and running mode. Very narrow terminals abbreviate the product title to keep the connection badge and Quit control visible. Dashboard identity is abbreviated as `550e8400…0000`; the full UUID and MQTT Client ID are available in Details together with broker URL/topic, transport, QoS, TLS verification, reconnects, legacy mode and extra counters.

The main panel uses real observation metadata: processing starts at the existing worker event; physical sending is observed after invoice rendering and before submission. The spooler adapter's only change is that notification; print sequence, bytes, outcomes and retry behavior are unchanged. Dry-run returns before the physical-sending event and is labelled simulation. No timer guesses that printing advanced to a different processing phase. A presentation-only ten-second interval returns a completed submission/simulation message to waiting; failures and uncertain outcomes remain visible until subsequent processing. Active work takes precedence over connection loss because jobs received earlier can finish while offline. Submitted output is explicitly unverified.

## Logging and safety

`internal/monitor/logger.go` is an asynchronous JSON sink. It writes `<data-dir>/logs/agent.log`, rotating at 2 MiB with three backups. New directories/files use private permissions where supported. Memory retains 200 log records and eight summaries; the outgoing log queue holds 256 records. Overflow increments a visible drop counter while application state continues to update. File/output failure is recorded once and is surfaced in the monitor; startup fails if the log directory cannot be opened.

In interactive mode, standard application logging is redirected to this sink and never writes over the dashboard. Headless mode additionally writes structured JSON records to stderr. Stdin/stdout must both be interactive TTYs; otherwise, or with `-headless`/`TERM=dumb`, the dashboard is disabled. `-show-device-id` bypasses the dashboard/logger and retains its machine-readable UUID output.

The monitor accepts operational metadata and full incoming print commands. Before validation, each command produces a `Print command received | payload=...` detailed record in the Logs view, rotating files and headless output. These payload records are not truncated and do not enter Recent Activity. It strips terminal control characters, removes credentials/query parameters from displayed broker URLs, redacts the configured password and common credential fields (including JSON and authorization header formats), and caps ordinary message length. Payload records bypass the length cap while retaining credential redaction and control-character cleanup.

## Dependencies

Bubble Tea `charm.land/bubbletea/v2 v2.0.0` and Lip Gloss `charm.land/lipgloss/v2 v2.0.0` require Go 1.24.2, which fits the project's Go 1.24.8 floor. They replace the initially considered deprecated v1 packages. Bubbles and a third-party log-rotation library are unnecessary. `go mod tidy` and `go mod vendor` update the committed dependency graph and vendor tree.

## Files

New: `domain/runtime.go`; `internal/monitor/{monitor,logger}.go` and tests; `internal/ui/{model,view,styles}.go` and tests; `infrastructure/mqttclient/runtime.go` and tests; `application/observer_test.go`; `cmd/printer/lifecycle_test.go`; this document and the implementation plan.

Modified: `cmd/printer/main.go` and CLI tests; observer hooks in `application/jobprocessor.go` and `infrastructure/mqttclient/mqtt.go`; MQTT integration tests; README; Go module/checksum files and vendor dependencies. Existing invoice rendering files are untouched by the TUI work.

## Verification

Tests cover concurrent counters and event ordering, bounded/redacted logs, JSON rotation, headless CLI output, graceful coordination, responsive views at 20–160 columns, real status updates after SUBACK, navigation/controls, old-session callback rejection, diagnostic classifications and preservation of existing print/MQTT behavior. A real macOS PTY dry-run smoke against an unavailable local broker exercises dashboard startup, D/L/R/Q, alternate-screen restoration and absence of JSON output over the dashboard. Tests do not contact the production broker or access a physical printer.

Run:

```bash
go test -mod=vendor -race ./...
go vet -mod=vendor ./...
GOOS=windows GOARCH=amd64 go vet -mod=vendor ./...
go build -mod=vendor ./cmd/printer
GOOS=windows GOARCH=amd64 go build -mod=vendor -o gmv-print-agent.exe ./cmd/printer
```

Native Windows terminal behavior still needs validation on the cashier machines; its code is cross-built and vetted here. The existing Windows-only physical printer and Credential Manager runtime validation remains a separate deployment check.

Final verification on 2026-12-08, including the operational refinement: all **73 tests passed across 12 packages** with the race detector; native and Windows-target `go vet` passed; native macOS and Windows amd64 builds passed. The latest executable passed the real PTY D/L/R/Q and terminal-restoration smoke test. Added regressions cover print-phase truth, five simple activities, metadata isolation, aligned panel sizes and visible connection/Quit controls at narrow widths. Independent review found no remaining actionable issues after the panel sizing and narrow-header/footer fixes.

The subsequent [local printer settings and environment-version update](local-printer-settings-plan.md) adds the P editor, persisted printer profiles, the selected printer name in Device Status, tuning values in Details, and APP_VERSION configuration. Latest full verification is **91 passing tests across 12 packages** with race detection, native/Windows vet and builds, and PTY edit/save/version/navigation/shutdown checks.
