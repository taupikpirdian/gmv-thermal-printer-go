# Future Laravel pairing integration

No Laravel pairing API is assumed to exist. The agent currently instantiates `application/pairing.Service` without a backend: status is `unavailable`, no code is generated, and printing continues normally. MQTT connected/online does not mean paired. This phase adds only the service boundary, JSON models and state transitions. It does not call HTTP endpoints, poll a live service, persist backend pairing ownership or add a GUI.

## Agent service boundary

Implement `pairing.Backend` when the backend contract and authentication are agreed:

```go
RequestCode(context.Context, pairing.CodeRequest) (pairing.CodeResponse, error)
CheckStatus(context.Context, pairing.StatusRequest) (pairing.StatusResponse, error)
```

`RequestCode` input:

```json
{"device_id":"device-uuid","device_name":"PC-KASIR-01","hostname":"CASHIER-01","app_version":"1.0.0"}
```

Response:

```json
{"pairing_id":"backend-generated-opaque-id","code":"012345","expires_at":"2026-12-08T08:05:00Z"}
```

Keep `code` as a string to preserve leading zeros. Only the backend generates codes. The agent validates six ASCII digits and a future expiration no more than five minutes away. Device clocks must be synchronized; future HTTP integration should account for backend clock skew.

`CheckStatus` input:

```json
{"device_id":"device-uuid","pairing_id":"backend-generated-opaque-id"}
```

Response: `{"status":"code_ready"}`, `{"status":"paired"}` or `{"status":"expired"}`. `unpaired` is also accepted as a pending result. The `pairing_id` binds status checks to the issued challenge, rather than accepting only a Device ID.

State transitions: `unavailable` without a backend; otherwise `unpaired` → `requesting` → `code_ready` → `paired` or `expired`. A failed/invalid code request produces `error`. Expired/consumed codes are removed from the displayed state. Status polling failures leave a valid pending code available until its deadline. Only one backend operation runs at a time. Request/Refresh methods take a context so the eventual HTTP adapter can enforce deadlines. Pairing does not control MQTT reconnection or the print worker during migration.

## Laravel work remaining

1. Agree API paths, HTTP methods, versioning and device enrollment authentication. No URL in this document represents an implemented endpoint. Do not reuse MQTT passwords as pairing codes or assume a UUID proves identity.
2. Implement cryptographically random six-digit codes with a five-minute lifetime, single-use consumption and rate limits on issuance, polling and browser redemption. Store and verify codes securely; never log them or expose them through MQTT.
3. Authenticate the browser user, authorize access to the target cashier/device, and atomically consume a valid code to associate the browser session/device. Handle expired, already-used, unknown and rate-limited challenges distinctly.
4. Return issue/status responses matching the models above. Define authenticated ownership lookup/revocation so an agent/browser can recover pairing state after restart. Code issuance alone must not grant access to another device.
5. Add the Go HTTP backend adapter and wire it into the existing service only after transport/auth contracts exist. Display the backend-issued code and expiry in the console or future tray UI; never manufacture a local code.
6. Update website print routing to use the paired device's exact topic, unique job IDs, QoS 1 and retain=false. Send a complete invoice payload until an authenticated invoice-fetch endpoint is explicitly implemented.
7. Persist the authoritative print queue in Laravel. Use retained device status plus heartbeat receive times for availability. Retry undelivered jobs with the same job ID; reconcile acknowledgements by event ID and treat `uncertain` as requiring operator review.
8. Provision unique MQTT credentials and broker ACLs per device separately from pairing. Add revocation/rotation, retention policy, user-visible print outcomes and operational monitoring.
