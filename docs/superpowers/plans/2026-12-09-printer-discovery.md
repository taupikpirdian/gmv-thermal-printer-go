# Dynamic Printer Discovery Implementation Plan

Goal: replace fixed printer choices with native Windows queue discovery and validated live selection.
Architecture: domain printer metadata; spooler catalog with bounded asynchronous calls; application validation before persistence; existing TUI commands and status worker; heartbeat continues using cached status.
Spec: user requirements in this session, 9 December 2026.

Constraints: preserve invoices, pairing, identity, MQTT topics and payload fields; no new dependencies; preserve saved and legacy queue names exactly; do not auto-select any queue, including the Windows default.

- [x] Add failing tests for exact Unicode names, validation rejection before persistence, blank initial selection, status precedence, dynamic UI selection/refresh and discovery errors.
- [x] Implement native EnumPrintersW level 2 (LOCAL | CONNECTIONS), bounded buffers/retries, GetDefaultPrinterW, OpenPrinterW validation, and explicit unsupported-platform handling. Isolate blocked native operations and limit concurrent calls.
- [x] Wire optional validator into PrinterSettingsService before durable write. Keep loading existing profiles permissive for missing queues. Remove trim operations from persistence and remove the model-specific default.
- [x] Replace fixed dropdown with asynchronous discovery, loading/error/empty states, R refresh, exact names, port/default/current markers and preserved missing selection. Ignore stale scan results.
- [x] Map status flags with faults before activity; expose not_configured/ready/unknown and retain access failure detail. Deduplicate status logs while keeping dashboard updates. Notify MQTT through a coalesced heartbeat trigger, retaining periodic heartbeats.
- [x] Run full tests, race checks, vet, macOS/Linux/Windows builds; document physical Windows checks still required.

Review focus: queue removed between scan/save; Unicode and boundary spaces; blocked driver during refresh/shutdown; old scan arrives after page reopened; spooler/API failure must not report not_installed or stop MQTT.

Verification: 176 tests passed with race detection; macOS and Windows vet passed; macOS/Linux amd64/Windows amd64 and 386 builds passed. Windows spooler tests compiled only. Physical acceptance checks are documented in docs/printer-status.md.
