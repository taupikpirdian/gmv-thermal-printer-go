# Device-aware Print Agent: design and implementation plan

## Existing application

The console entrypoint loads environment/XML configuration, connects once using Paho, subscribes at QoS 0 to a merchant topic, and opens a Windows printer inside the MQTT callback. It calls `PrintInvoiceUseCase.Execute` to render the existing invoice. There is no GUI, tray, durable identity, job queue, deduplication, acknowledgement, or pairing service. Reconnect is enabled but subscription recovery is not implemented. Raw customer payloads are logged, and the current renderer assumes numeric detail values.

## Architecture and choices

Preserve invoice rendering and ESC/POS bytes. Separate the Windows spooler adapter from the portable encoder, so dry-run and mocked tests work on macOS/Linux. Keep Paho and standard-library JSON persistence instead of adding a database or MQTT library. A private per-user data directory holds a UUID identity and atomic state snapshots; an OS file lock prevents two processes using the same identity. Separate data directories represent separate installations. Never embed identity in a distributed binary.

Use one durable serial job worker. Persist receipt before acknowledging MQTT, persist `processing` before any printer side effect, and persist terminal state and outgoing acknowledgement together. Recover interrupted `processing` jobs as `uncertain`; never retry them automatically. Preserve an acknowledgement outbox across disconnections. Queue entries contain the invoice, so queued jobs can resume after restart. Refuse to start with corrupt state.

One clean-session MQTT client subscribes only to its UUID topic, with QoS 1 and manual incoming acknowledgements. A supervisor owns connect/reconnect/resubscribe, using exponential backoff capped at 60 seconds. Publish retained online only after SUBACK; use retained offline LWT and graceful offline publication. Keepalive is 30 seconds. Heartbeat defaults to 15 seconds and reports printer `unknown` when physical readiness cannot be verified. TLS uses normal certificate verification. Do not expose credentials in logs.

The new job envelope carries `job_id`, `device_id`, `action=print`, and the existing invoice under `payload` (flattened invoice fields are also accepted). Reference-only invoices cannot be printed without a backend fetch service. A configurable transition mode accepts metadata-free legacy invoices on the device topic and deduplicates canonical payload hashes. It never subscribes to merchant or wildcard topics. Retained commands are rejected.

Pairing remains independent of MQTT: define request/response types, a backend service interface, and states without choosing a live endpoint or generating local codes. No new GUI or HTTP server is introduced.

## Alternatives

- An embedded SQL database offers stronger scaling but adds a dependency/deployment surface; atomic JSON snapshots fit the current small desktop agent. Disk errors stop admission/processing rather than allow unsafe printing.
- Paho's built-in reconnect is convenient but has separate initial-connect retry behavior. A single supervisor makes both initial failure and resubscription failure use the same bounded backoff and avoids duplicate reconnect owners.

## Implementation sequence

- [x] Test then implement persistent UUID, OS process lock, atomic job state, recovery and outbox.
- [x] Test then implement payload validation, serialized processing, deduplication and printer outcomes.
- [x] Test then implement supervised MQTT lifecycle, device topics, status and heartbeat using a local fake MQTT broker.
- [x] Add the platform printer adapter, safe dry-run entrypoint, pairing interface/state, and configuration validation.
- [x] Document contracts, two-agent dry-run testing, pairing backend work and limitations; run race tests, vet and Windows cross-build.

## Verification focus

Cross-device and retained commands never print. Duplicate/in-flight/restarted jobs never reprint. Storage errors never permit untracked side effects. Offline startup and reconnect do not terminate the process. Lost subscriptions retry rather than report online. Spool submission never claims physical success. Tests must not access the production broker or physical printer.
