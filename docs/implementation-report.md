# Device-aware Print Agent implementation report

## Existing-code analysis and resulting architecture

The existing application was a console MQTT subscriber with a Windows-only printer import in its entrypoint and ESC/POS encoder. MQTT callbacks parsed and printed invoices directly, using a merchant topic at QoS 0. It logged full invoice payloads, had no durable identity or job history, and did not restore subscriptions after reconnect. There was no GUI, system tray, pairing API, local queue or acknowledgement publication.

The refactor keeps the existing invoice renderer and layout. Its ESC/POS encoder now accepts `io.Writer`; the Windows-specific open/document/write/end lifecycle is isolated in a spooler adapter. Portable dry-run rendering uses the same renderer and encoder. No dependencies or dependency versions were added; the existing `golang.org/x/sys` dependency is now direct for Windows file locking and Credential Manager access.

Startup now opens a private persistent store and acquires an OS lock. That store generates a UUID once and persists it with job history, queued invoice payloads and an acknowledgement outbox. One worker processes jobs serially. A separate MQTT supervisor owns clean-session connections, device-only subscriptions, verified WSS, bounded exponential reconnect, retained online/offline/LWT and configurable heartbeat. A failure to persist required state stops the agent; interrupted processing becomes `uncertain` and is never automatically retried.

Pairing is a separate service boundary and in-memory state machine without a configured backend. It does not block existing printing or produce local codes. No GUI was added because the existing application has none. The console shows identity, operating mode and pairing status, and `-show-device-id` supports copying the ID.

The existing XML settings fallback had applied printer defaults before reading XML and skipped XML when merchant fields were populated. This is corrected so missing printer settings can fall back to XML before defaults. A regression test verifies XML fallback and environment precedence. Image loading now has download/decode limits without changing invoice layout or the existing optional-logo behavior.

## Files modified

| File | Change |
| --- | --- |
| `.env.example` | WSS, device settings, heartbeat, dry-run and credential storage examples |
| `README.md` | English setup, identity lifecycle, migration, builds and two-agent test guide |
| `go.mod` | Mark already-vendored `golang.org/x/sys` as a direct dependency |
| `cmd/printer/main.go` | Wire durable state, worker, MQTT, pairing boundary, CLI options and signal shutdown |
| `infrastructure/config/settings.go` | Correct XML printer fallback/default ordering |
| `infrastructure/escpos/printer.go` | Replace Windows-specific writer type with `io.Writer`; preserve ESC/POS commands |
| `infrastructure/escpos/image.go` | Bound download duration/body and decoded image size |
| `infrastructure/mqttclient/mqtt.go` | Replace one-shot merchant subscriber with supervised device MQTT lifecycle |

The local ignored `.env` was also updated only to use `wss://mqtt-gmv.rancangapp.com:443/mqtt`; existing credential values were preserved.

## Files created

| Files | Responsibility |
| --- | --- |
| `.gitignore` | Exclude local secrets, executable output and local test state |
| `domain/jobs.go` | Job, record, acknowledgement and outcome models/statuses |
| `application/jobvalidation.go` | Routing/action/invoice validation and legacy hash compatibility |
| `application/jobprocessor.go` | Durable admission, serial worker, terminal outcomes and safe recovery boundary |
| `application/jobprocessor_test.go` | Validation, deduplication, serialization, panic and persistence failure tests |
| `application/pairing/service.go`, `service_test.go` | Future backend contract and independent pairing state tests |
| `infrastructure/localstate/store.go`, `store_test.go` | Atomic snapshots, UUID, durable queue/history/outbox and recovery tests |
| `infrastructure/localstate/lock_windows.go`, `lock_unix.go` | OS process lock and filesystem synchronization |
| `infrastructure/config/agent.go`, `agent_test.go`, `settings_test.go` | Agent settings, credentials/CA loading and configuration tests |
| `infrastructure/credentials/read_windows.go`, `read_other.go` | Read existing Windows Generic Credentials; explicit unsupported-platform error |
| `infrastructure/spooler/printer.go`, `submit_windows.go`, `submit_other.go`, `printer_test.go` | Shared rendering, real Windows submission, dry-run and output tests |
| `infrastructure/escpos/image_test.go` | HTTP error and oversized-logo rejection tests |
| `infrastructure/mqttclient/mqtt_test.go` | In-process verified TLS/WebSocket MQTT integration tests |
| `cmd/printer/main_test.go` | Actual CLI identity/isolation and immediate SIGTERM shutdown smoke test on Unix |
| `docs/device-agent-plan.md` | Existing-code analysis, design choices and completed implementation sequence |
| `docs/mqtt-contract.md` | Topic, command, acknowledgement, monitoring and ACL contract |
| `docs/pairing-contract.md` | Future pairing API models/state and Laravel follow-up work |
| `docs/implementation-report.md` | This report |

## Verification

Verification runs use temporary directories and mock/local services, with no physical printer or production broker access:

- Unit and integration tests cover persistent distinct UUIDs, simultaneous-instance locking, queued payload recovery, durable deduplication/outbox and interrupted processing recovery.
- Processor tests cover mismatched targets, retained deliveries, malformed metadata/invoices, legacy compatibility, duplicate jobs across restart, serial processing, spool outcomes, printer panic, full queues and storage failures before/after submission.
- WSS integration tests cover certificate verification, CONNECT/LWT flags, exact QoS 1 subscriptions, two simultaneous devices, heartbeat, outbox delivery, reconnect/resubscribe, refused subscription, outage startup, insecure-transport rejection, slow acknowledgements and concurrent storage/network failure.
- Pairing tests cover unavailable backend, backend-only code issuance, six-digit format, five-minute bounds, expiry and paired state.
- The actual CLI smoke test verifies generated IDs across two installations/restarts, dry-run startup and graceful termination immediately after startup becomes visible.

Final verification on 2026-12-08:

| Check | Result |
| --- | --- |
| `go test -mod=vendor -race ./...` | 44 tests passed across 10 packages |
| `go vet -mod=vendor ./...` | Passed |
| `GOOS=windows GOARCH=amd64 go vet -mod=vendor ./...` | Passed |
| Native macOS build | Passed |
| Windows amd64 cross-build | Passed |
| `git diff --check` | Passed |
| Standalone CLI smoke test | Distinct/persistent UUIDs and immediate SIGTERM shutdown passed |

Review identified and resolved plaintext downgrade, lost fatal storage errors, heartbeat starvation under outbox backlog and unbounded logo loading. Shutdown signal handling is registered before startup logging to avoid an early termination window discovered by the CLI smoke test.

## Deployment boundaries

Actual Windows physical output, Windows Credential Manager reads and production Mosquitto behavior still need runtime validation on the cashier computers. `submitted` proves only spooler acceptance. `success` is reserved for a future adapter that verifies physical output. Printer monitoring currently reports `unknown`.

JSON snapshots keep all job history and invoices; provision disk space and protect the directory. Per-user default storage means different OS accounts receive different identities. Never distribute an existing state directory with the binary. Stable identity and a spooler cannot provide a transactional exactly-once physical print guarantee; `uncertain` requires manual reconciliation.

The migration default accepts legacy invoice bodies on device topics, using canonical hashes for deduplication. Intentional identical reprints require a new explicit job ID. Producers must migrate from merchant topics and must use QoS 1 with retain=false. Backend queue persistence is required because agent sessions are clean.

## Remaining Laravel work and operator guide

The [pairing contract](pairing-contract.md) lists backend code issuance/redemption, five-minute expiration, single use, rate limits, enrollment authentication, browser/device authorization, ownership recovery/revocation, print routing, durable backend jobs and acknowledgement reconciliation. Per-device MQTT credentials and broker ACL provisioning are also pending, outside this change.

The [README](../README.md#testing-two-independent-agents-safely) provides commands for two dry-run agents with separate persistent data directories and manual isolation, duplicate, restart, heartbeat, reconnect and LWT checks. The [.env example](../.env.example) provides complete configuration. No Laravel, frontend, database, Nginx, tunnel or production broker settings were modified.
