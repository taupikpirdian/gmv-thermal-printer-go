# Copy device data for website pairing

Add C / Copy pairing data to the dashboard and Details. Copy only the existing pairing.CodeRequest allowlist: full device_id, device_name, hostname and app_version. Exclude MQTT credentials, broker/topic, invoices, local paths and printer settings. This exports device metadata for future website integration; it neither creates a backend pairing code nor changes pairing status.

Use asynchronous native clipboard writing on macOS (pbcopy) and Windows (PowerShell Set-Clipboard, UTF-8 stdin, fixed command, hidden window). Never interpolate device data into shell/PowerShell source. No clipboard reads or new dependencies. Skip native clipboard in SSH sessions and use the existing Bubble Tea OSC52 command as fallback. Native command success can show copied; OSC52 has no reliable acknowledgement, so show requested / paste to verify. Keep a short visible toast without logging payloads. Editing printer settings must continue treating C as text, and shutdown must cancel pending native commands.

Verify JSON allowlisting, full ID/Unicode, no backend/credential export, asynchronous success/failure/fallback UX, form isolation, narrow shortcut widths, vendor race tests/platform builds and PTY OSC52 output using a test-only PATH-isolated helper (no changes to the user's real clipboard).
