# Cashier-facing terminal dashboard

Preserve the existing device/MQTT/job lifecycle. Changes are presentation-only, plus observational phase metadata from existing runtime events and a notification immediately after rendering/before physical submission. No printing order, data format, retry, identity, topic, acknowledgement, heartbeat, pairing or deduplication changes.

The main dashboard contains a compact version/uptime/mode header with ONLINE/OFFLINE/RECONNECTING, a prominent print-state panel beside concise device/service status, four numeric statistic cards, and up to five newest-first activity summaries. IDs are abbreviated on the dashboard and fully available in Details. Technical MQTT/transport/QoS/TLS/reconnect/legacy metadata and extra counters move to Details. Headless logging and the full Logs page retain their existing behavior.

At normal terminal widths, main/device panels have equal height, statistics run horizontally, and activity adapts to remaining height. Narrow screens stack panels and use two statistic columns; short screens retain scrolling and shortcuts. Avoid filling large terminals with blank lines. Use existing Bubble Tea/Lip Gloss only.

Main print state comes from typed runtime observations, never parsed log text. Active processing takes precedence over connectivity because already-received jobs can finish offline. Physical submission is labelled submitted/unverified; dry-run completion is labelled simulation. Failures/uncertain outcomes remain prominent until a subsequent job arrives. Recent submission/simulation messages return to waiting after a short presentation interval; this has no processing effect.

Validation: view/state tests for real phases, offline processing, dry-run semantics, five concise activities, technical-detail separation and compact dimensions; observer tests for the sending boundary; full vendor/race tests, vet, macOS/Windows builds and PTY controls/shutdown smoke test. No production broker or physical printer is used in tests.

Completed verification: 73 tests across 12 packages pass with the race detector; native/Windows vet and builds pass. Real PTY dry-run verifies D/L/R/Q, restoration of the alternate screen and no log contamination. Independent review findings about total border width in Lip Gloss v2 and narrow controls are fixed and covered by regressions. Existing dependencies are unchanged.
