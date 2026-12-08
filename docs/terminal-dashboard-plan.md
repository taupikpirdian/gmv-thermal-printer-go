# Terminal dashboard design and implementation plan

## Existing code and boundaries

`cmd/printer` starts the durable serial worker and MQTT supervisor and waits for both on shutdown. `Agent.Reconnect` already provides a nonblocking reconnect request. MQTT subscription readiness and heartbeat completion are known inside the supervisor; print admission and outcomes are known inside `JobProcessor`. Standard `log` calls currently write sequentially to stderr. Existing identity, queue, deduplication, TLS and spooler behavior must remain unchanged.

## Design

Use Bubble Tea v2.0.0 and Lip Gloss v2.0.0 (their Go 1.24.2 requirement is compatible with Go 1.24.8); no Bubbles dependency is needed. The initially considered v1 releases were replaced after Go reported them deprecated. Preserve existing application/infrastructure packages rather than move them. Add `internal/monitor` for concurrency-safe snapshots, bounded logs/activity and coalesced nonblocking change notifications. Business and MQTT code emit typed, payload-free runtime events through a small domain observer interface. Emitting never calls a renderer, writes a log file or waits for a UI consumer. UI reads snapshots and requests existing reconnect/shutdown controls.

`internal/ui` renders a restrained dashboard with header, device/services, MQTT/statistics and the last eight significant activities. At 100+ columns, cards use two columns; narrower terminals stack cards. Very small terminals get a compact, scrollable/clipped view. A one-second tick updates uptime/heartbeat age; state-change notifications trigger immediate refresh. `D` and `L` open details and bounded log views; navigation does not suspend service workers. `R` queues the existing reconnect request; `Q` cancels the service context and keeps the UI visible until workers finish.

Interactive mode requires both stdin and stdout to be TTYs and a usable TERM. `-headless`, redirected streams and service execution use JSON structured stderr logs. Both modes write JSON rotating log files in the device data directory. A bounded asynchronous log queue prevents disk/terminal I/O from blocking MQTT/printing; overload drops logs and reports a drop count, without changing operational counters/state. Keep at most 200 log entries and eight significant activities in memory. Do not log payloads, pairing codes or credentials; sanitize terminal controls and redact configured secrets/credential-like fields before storage/rendering. Rotation uses standard-library code (three backups, 2 MiB each by default).

Counters describe this process run: unique received jobs, processed outcomes, failures and duplicates; pending is the live durable queue depth including startup recovery. `submitted` and dry-run outcomes never claim verified physical success. Printer stays `unknown` because the adapter cannot verify readiness. MQTT connection and subscription statuses are separate; subscription becomes active only after QoS 1 SUBACK. Pairing remains independent/unavailable until its backend exists. Reconnect attempts are counted from actual connection attempts after the first.

## Alternatives considered

- Polling the entire job store on each UI refresh would avoid events but couples rendering to disk/history and misses transient outcomes. Typed events keep UI independent and add no blocking I/O.
- Routing application output through Bubble Tea printing commands preserves sequential logs but does not provide the requested stable dashboard. A dedicated log sink avoids corrupting terminal rendering and supports headless operation.

## Implementation steps

- [x] Test and implement monitor snapshots, typed events, queue statistics and bounded/redacted activity/log storage.
- [x] Test and implement asynchronous rotating JSON logs and headless output.
- [x] Add observer hooks at existing MQTT/worker transitions, preserving lifecycle ownership and durable ordering.
- [x] Test and implement responsive dashboard, details/log navigation, reconnect/shutdown commands and TTY detection.
- [x] Wire startup/headless/interactive modes; update CLI smoke tests and documentation.
- [x] Run tidy/vendor, full race tests, vet, macOS/Windows builds, and a real PTY dry-run smoke against a local unavailable test broker.

## Validation focus

No UI waits or log-file writes in producer callbacks; exact queue/status counters under concurrent events; disconnected and subscription-denied states; no false physical-success claims in dry-run; no credential or terminal escape leakage; bounded memory/files; clean headless output; responsive controls while MQTT reconnects; graceful exit without duplicate clients; no invoice/layout changes.
