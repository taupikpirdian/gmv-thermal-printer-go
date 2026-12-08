# MQTT contract

## Transport and identity

Use MQTT 3.1.1 over `wss://mqtt-gmv.rancangapp.com:443/mqtt`, authenticated with a username and password. Normal TLS certificate/hostname verification remains enabled. Plaintext MQTT and WebSocket URLs are rejected. `MQTT_CA_FILE` optionally adds trusted CA certificates. Device ID is a generated, persisted UUID, never an authentication credential. Client ID is always `gmv-printer-{device_id}`; `MQTT_CLIENT_ID` cannot override it.

| Topic | Agent action | QoS | Retained |
| --- | --- | --- | --- |
| `gmv/printer/{device_id}/print` | Subscribe | 1 | Publisher must use false |
| `gmv/printer/{device_id}/ack` | Publish | 1 | false |
| `gmv/printer/{device_id}/status` | Publish | 1 | true |
| `gmv/printer/{device_id}/heartbeat` | Publish | 1 | false |

Only the exact device print topic is subscribed. There are no merchant, shared or wildcard subscriptions. Publishers must use QoS 1; a subscription cannot upgrade a QoS 0 publication. Messages delivered with the retained flag are rejected. MQTT 3.1.1 does not reveal whether a live publication was originally sent with retain=true, so the publisher/broker must also enforce the no-retained-command rule.

Clean session is enabled. The backend must persist jobs and resend unacknowledged jobs after the agent returns online, using the same `job_id`. A broker session is not the durable job queue. Keepalive is 30 seconds; connect timeout is 10 seconds. One supervisor retries initial connections, disconnections and failed subscriptions with delays of 1, 2, 4, 8, 16, 32 and 60 seconds (capped). A session lasting over a minute resets the backoff. Successful reconnect always repeats the subscription before online status is published.

## Print command

```json
{
  "job_id": "550e8400-e29b-41d4-a716-446655440001",
  "device_id": "550e8400-e29b-41d4-a716-446655440000",
  "invoice_id": "INV-001",
  "action": "print",
  "created_at": "2026-12-08T08:00:00Z",
  "payload": {
    "merchant_name": "Garuda Multi Valasindo",
    "no_order": "INV-001",
    "tanggal": "2026-12-08",
    "detail_order": [
      {"currency": "USD", "amount": 100, "rate": "16000", "total": 1600000}
    ],
    "sub_total": 1600000,
    "total": 1600000,
    "header": {"title": "INVOICE PEMBELIAN"},
    "footer": {"note_id": "Thank you"}
  }
}
```

All existing invoice fields remain available under `payload`. Flat payloads combining routing metadata with existing invoice fields are also accepted. A reference-only command containing just `invoice_id` is rejected: no invoice-fetch API exists yet. A print-ready payload must contain `merchant_name` and `no_order`. `job_id`, `device_id` and `action` must all be supplied for the new format; action must equal `print` and the device must match local state. Optional `created_at` must use RFC3339. Job IDs are limited to 128 ASCII letters, digits or `-_.:`. Maximum command size is 1 MiB and maximum detail rows is 1,000. Detail amount/total values must be nonnegative JSON numbers below the int64 limit. Unsupported control characters are rejected, as are non-HTTP(S) logo URLs or URLs containing credentials. Logo requests have a 15-second timeout, a 4 MiB body limit and a 4-megapixel decoded dimension limit. Existing best-effort optional-logo behavior remains unchanged.

With `ALLOW_LEGACY_PAYLOAD=true` (the migration default), metadata-free existing invoice JSON is accepted only on the device topic. A canonical JSON SHA-256 hash becomes its job ID. Repeating identical legacy payloads is treated as a duplicate indefinitely, including intentional reprints. Use explicit new job IDs for intentional reprints, and disable legacy mode once publishers migrate. Old merchant topics and arbitrary `MQTT_TOPIC` overrides are not supported.

## Processing and acknowledgements

Acceptance and the `received` event are persisted before MQTT PUBACK. A single worker persists `processing` before rendering/submitting. Each state transition and outgoing event are persisted together. The local queue holds up to 100 waiting jobs. Queue overflow produces a rejection acknowledgement without recording a processed job, so Laravel can retry admission later with the same job ID. Job history is not automatically pruned, so deduplication remains valid after restarts. The current JSON snapshot implementation targets a small desktop installation; size state storage for invoice history and monitor its growth. A higher-volume deployment can replace the store behind its interface.

```json
{
  "event_id": "550e8400-e29b-41d4-a716-446655440002",
  "job_id": "550e8400-e29b-41d4-a716-446655440001",
  "device_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "submitted",
  "message": "Print job submitted to Windows spooler; physical printing is not verified",
  "timestamp": "2026-12-08T08:00:01Z"
}
```

| Status | Meaning |
| --- | --- |
| `received` | Validated and durably queued |
| `processing` | Worker started; a printer side effect may follow |
| `submitted` | Accepted by the Windows spooler; physical output is unverified |
| `success` | Reserved for an adapter that actually verifies physical printing; the current adapter never emits it |
| `failed` | Rejected or failed before a known printer submission |
| `duplicate` | Job already exists; original status is included in the message, with no reprint |
| `uncertain` | Partial/interrupted submission, printer panic or restart during processing; manual reconciliation required |

Jobs already recorded with any status are never automatically submitted again. Jobs that were only `received` resume after restart. Jobs found `processing` become `uncertain`, even if the crash happened before printer submission: avoiding duplicates takes priority. There is no exactly-once transaction spanning the filesystem and a physical printer. Operators must inspect uncertain outcomes before creating a new job ID for a deliberate reprint.

Acknowledgements remain in a durable outbox until the broker confirms QoS 1 delivery. Network interruption can repeat an event; backend consumers must deduplicate by `event_id` and preserve per-job state transitions. A `duplicate` event does not replace the original terminal result. Malformed/unroutable commands are logged without raw payloads; a `failed` acknowledgement is stored only when a safe job ID and the correct local Device ID can be identified. Storage failures stop the agent rather than permit untracked printing.

## Status and heartbeat

Online status is retained and published only after successful QoS 1 SUBACK:

```json
{"device_id":"device-uuid","status":"online","timestamp":"2026-12-08T08:00:00Z"}
```

Normal shutdown publishes retained `offline`, then disconnects. The retained LWT publishes `offline` after abnormal connection loss. MQTT 3.1.1 fixes the LWT body at CONNECT time: its timestamp is when the will was armed, not the actual time of disconnection. Backend monitoring should record its own receive time. An abrupt outage may take the broker's keepalive detection period to become visible.

Heartbeat defaults to every 15 seconds (`HEARTBEAT_INTERVAL=15s`), independently of acknowledgement backlog:

```json
{
  "device_id":"device-uuid",
  "device_name":"PC-KASIR-01",
  "hostname":"CASHIER-01",
  "mqtt_connected":true,
  "printer_status":"unknown",
  "app_version":"1.0.0",
  "dry_run":false,
  "timestamp":"2026-12-08T08:00:15Z"
}
```

`unknown` is intentional: no current OS/printer integration verifies physical readiness. MQTT connectivity and pairing are independent states. Heartbeats are not retained; the backend records last-seen time and applies an offline threshold.

## Broker/backend security work

Provision unique per-device credentials. ACLs should grant each device read access only to its `/print` topic and write access only to its `/status`, `/heartbeat` and `/ack` topics. Do not authorize access just because the client knows a UUID. Publisher authentication, device ownership and browser pairing authorization belong to Laravel. Broker ACL/provisioning changes are outside this implementation.
