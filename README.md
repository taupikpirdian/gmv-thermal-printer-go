# GMV Print Agent — EPSON TM-U220

A Go Print Agent with a realtime terminal dashboard that receives GMV invoice jobs over MQTT and submits the existing ESC/POS receipt layout to a Windows printer. Each installation has a persistent UUID, its own MQTT subscription, a serial print queue and durable job deduplication. The invoice layout and ESC/POS encoder are preserved.

Physical printing uses the existing Windows printer library, previously tested with the EPSON TM-U220. macOS and Linux support builds, dry-run rendering and automated tests. The dashboard uses Bubble Tea v2 and Lip Gloss v2. Windows hosts the same dashboard in a native window with System Tray integration; a headless mode supports services and redirected output.

## Requirements

- Go `1.24.8` or later to build.
- Windows with the printer installed for physical printing.
- A WSS MQTT broker with username/password authentication. Default: `wss://mqtt-gmv.rancangapp.com:443/mqtt`.
- A writable local configuration directory for identity, queued invoices, job history and pending acknowledgements.

## Configuration

Copy `.env.example` to `.env` and supply your MQTT credentials. Configure the printer locally using **P — Printer Settings** in the dashboard. Credentials must never be committed. The local `.env` and executable files are ignored by Git.

```dotenv
APP_VERSION=v1.0.0
MQTT_BROKER_URL=wss://mqtt-gmv.rancangapp.com:443/mqtt
MQTT_USERNAME=your-device-username
MQTT_PASSWORD=your-device-password
DEVICE_NAME=PC-KASIR-01
HEARTBEAT_INTERVAL=15s
DRY_RUN=false
ALLOW_LEGACY_PAYLOAD=true
AGENT_DATA_DIR=
```

| Setting | Behavior |
| --- | --- |
| `WEB_URL` | Website base URL for browser pairing checks; e.g. `http://localhost:8000` locally or HTTPS in production; configure together with the API key |
| `PRINTER_AGENT_API_KEY` | Bearer API key matching the backend; never logged; empty with WEB_URL disables pairing checks |
| `APP_VERSION` | Application version shown in the dashboard, logs, heartbeat and pairing metadata; default `v1.0.0` |
| `AGENT_DATA_DIR` | Empty uses the OS user's configuration directory plus `GMVPrintAgent` |
| `DEVICE_NAME` | Display name; defaults to hostname and is independent of Device ID |
| `HEARTBEAT_INTERVAL` | Default `15s`; accepted range `1s` to `1h` |
| `DRY_RUN` | Renders the invoice without opening a physical printer; default false |
| `ALLOW_LEGACY_PAYLOAD` | Default true during migration; false requires job routing metadata |
| `MQTT_CREDENTIAL_TARGET` | Optional Windows Generic Credential name; overrides other credential sources |
| `MQTT_PASSWORD_FILE` | Optional protected password file; overrides environment password |
| `MQTT_CA_FILE` | Optional PEM file adding trusted CAs; certificate verification stays enabled |
| Local printer profile | Configure name/character width/legacy OFFSITE through **P**; stored per device |

The existing `MQTT_AUTH_USERNAME`/`MQTT_AUTH_PASSWORD` aliases and XML settings loader remain available. Environment settings take precedence over values loaded from `setting.xml`. The loader searches embedded configuration, `.env` in the working directory, `.env` beside the executable, then legacy `%APPDATA%/MidasPrinter/.env` and `%ProgramData%/MidasPrinter/.env`, then `%APPDATA%/GarudaPrintAgent/.env` for older installations, and finally `%APPDATA%/GMVPrintAgent/.env`; later files override earlier ones. The Garuda installer writes the final per-user file, so installed credentials remain available when the executable or working directory changes. Use a dedicated application folder and remove stale overrides when migrating. Explicit command-line data directory, device name and dry-run flags override their loaded settings.

A saved local printer profile takes precedence over all legacy printer environment/XML values. `PRINTER_NAME`, `PAPER_WIDTH` and `OFFSITE` are migration fallbacks only when no profile has been saved; they are no longer needed in new `.env` files. Obsolete merchant topics, manually assigned Client IDs and MQTT_HOST/MQTT_PORT values can be removed.

`MQTT_HOST`, `MQTT_PORT`, `MQTT_CLIENT_ID`, `MQTT_TOPIC` and `MQTT_TOPIC_PREFIX` no longer select transport, identity or routing. Migrate old configurations to the WSS URL above. Plaintext `tcp://` and `ws://` URLs are rejected.

On Windows, prefer an existing Generic Credential in Windows Credential Manager: set its target name as `MQTT_CREDENTIAL_TARGET`, its username as the MQTT username, and its password as the MQTT password. The agent reads the stored credential but does not provision it. Leave plaintext password variables empty when using this option. Non-Windows dry-run tests can use environment credentials or a protected password file. The agent records full incoming print payloads in detailed logs, including dry runs, duplicates and rejected commands. Configured secrets and common credential fields remain redacted.

## Identity and local storage

The first launch generates a UUID and saves it in `state.json` inside the data directory. Restarting the application or computer preserves the ID. The MQTT Client ID is always `gmv-printer-{device_id}`. Distribute the binary, not the data directory: copying state to another computer also copies its identity. The default directory is per OS user; installations run under different users have separate identities.

Examples of default data directories:

- Windows: `%APPDATA%\GMVPrintAgent`
- macOS: `~/Library/Application Support/GMVPrintAgent`
- Linux: `${XDG_CONFIG_HOME:-~/.config}/GMVPrintAgent`

The directory also stores invoice data, job status and the acknowledgement outbox. Protect it with filesystem permissions and retain it across upgrades. Do not delete or edit it to resolve a connection issue: deleting it loses both identity and deduplication history. A process lock prevents simultaneous agents from sharing the same directory. Corrupt state causes startup to fail rather than silently reset identity/history.

Display or initialize the Device ID without connecting to MQTT or printing:

```bash
go run -mod=vendor ./cmd/printer -show-device-id
```

Use the same `-data-dir` option when inspecting a custom installation, and stop any agent currently using that directory first. Copy the command's UUID output when registering the device with future backend tooling.

## Building and running on Windows

The `vendor/` directory is generated locally and ignored by Git. Run `go mod vendor` after cloning or updating dependencies before using `-mod=vendor`.

```powershell
go mod vendor
go build -mod=vendor -ldflags "-H=windowsgui" -o garuda-print-agent.exe ./cmd/printer
.\garuda-print-agent.exe
```

The realtime dashboard shows device identity, MQTT connection and subscription readiness, printer/pairing state, last heartbeat, reconnect attempts, print statistics and recent activity. On Windows, printer status follows the selected printer's spooler/driver status; it is checked at startup and every five seconds. Dry run and unsupported platforms keep `unknown`. With `WEB_URL` and `PRINTER_AGENT_API_KEY` configured, pairing is checked at startup and every 30 seconds. Failures mark the last count stale. Without both settings, pairing reports `unavailable`. Pairing does not prevent printing. On Windows, **X**, **Q** and **Ctrl+C** hide the dashboard to the System Tray; **Exit Application** in the tray requests graceful shutdown. On macOS/Linux, **Q** or **Ctrl+C** retain their shutdown behavior.

The Windows tray uses the application logo, dynamic MQTT/printer status, **Open Application**, and **Exit Application**. Double-click the icon or launch the executable again to restore the same window. A per-user/session named mutex prevents duplicate workers/connections, including headless launches. One notification is requested on the first hide of each session. The active print can finish during shutdown; a worker still blocked after 15 seconds causes a failure exit so Task Scheduler can restart it. Windows logoff/shutdown gets a shorter, four-second cleanup window. See [Windows desktop and startup details](docs/windows-desktop.md).

## Terminal dashboard and headless mode

Windows opens its dashboard by default. macOS/Linux enable the terminal dashboard when stdin and stdout are TTYs:

```bash
# Interactive production mode (Windows physical printer)
go run -mod=vendor ./cmd/printer

# Interactive dry-run mode (including macOS)
go run -mod=vendor ./cmd/printer -dry-run

# Explicit headless mode
go run -mod=vendor ./cmd/printer -headless

# Headless dry-run mode for local tests
go run -mod=vendor ./cmd/printer -dry-run -headless
```

On macOS/Linux, redirected input/output, system services and `TERM=dumb` automatically select headless mode. On Windows, use `-headless` explicitly for service/CLI operation; it has no visible dashboard or tray but retains the instance gate and shutdown IPC. A second GUI launch cannot turn an existing headless session into a dashboard. Headless logs are JSON on stderr. The existing `-show-device-id` command still prints only the UUID and exits; use a console-subsystem build for interactive CLI output on Windows.

| Key | Action |
| --- | --- |
| `R` | Request MQTT reconnect through the existing supervisor |
| `D` | Open full device details, statuses and log-file location |
| `L` | Open the latest detailed logs without stopping MQTT or printing |
| `P` | Edit and save this device's printer settings |
| `Esc` / `B` | Return to the dashboard |
| `↑` / `↓`, `J` / `K` | Scroll the current view |
| `PgUp` / `PgDn`, `Home` / `End` | Page through long views; End resumes log following |
| `Q` / `Ctrl+C` | Hide to tray on Windows; request graceful shutdown on macOS/Linux |

The operational dashboard puts the current print state beside concise device status, with a short Device ID and four numeric cards: Received, Pending, Processed (or Simulated in dry-run mode), and Failed. Full identity, MQTT connection details, QoS/TLS, reconnect attempts, legacy mode and duplicate counts are available under **D**. Main status distinguishes preparing an invoice, sending it to the printer, unverified spooler submission, simulation and failures. Failed/uncertain outcomes stay visible until new processing begins; recent submission/simulation messages return to waiting after ten seconds.

Use **T — Test Print** on the dashboard, or **Ctrl+T** in Printer Settings, to print a short diagnostic slip using the saved printer name and paper width. Save any settings edits first. The slip follows the GMV printer test layout: company header, printer name, date/time with timezone, source and paper width, character samples, normal/bold text, and separate LEFT/CENTER/RIGHT alignment checks. It ends with END OF TEST PRINT, BUKAN BUKTI TRANSAKSI and GMV Printing Service, followed by paper feed and cut. Test printing works without MQTT pairing and runs one at a time with invoices. Results appear in the dashboard and Logs; spooler acceptance still requires checking the paper output. Dry Run renders the test page without accessing the printer. Local tests do not change invoice counters or send backend acknowledgements.

Wide terminals use aligned panels; narrow terminals stack them with scrolling and two statistic columns. Header and shortcuts stay visible without padding large screens with blank space. Status labels use text plus green (connected/submitted), yellow (warning/reconnecting/dry-run), red (disconnected/failure) and gray (unknown/unavailable). Routine heartbeats update the timestamp without adding activity rows. Recent Activity shows at most five simple summaries, newest first, with fewer rows on short terminals; detailed logs retain at most 200 entries in memory.

Statistics describe the current process run: Received counts newly accepted unique jobs, Duplicate counts deduplicated deliveries, Processed counts completed processing attempts, and Failed includes uncertain outcomes requiring reconciliation. Pending reflects the durable queue and includes recovered jobs from earlier runs. Dry-run completions are labelled simulations with no physical printing. A spooler `submitted` outcome is displayed separately from verified physical success; the current adapter cannot verify physical output.

Both interactive and headless modes write detailed JSON logs to `<data-dir>/logs/agent.log`. Files rotate at 2 MiB with three backups (`agent.log.1` through `.3`). Logging is asynchronous with a bounded queue: slow disks or output consumers cannot block the MQTT handler or print worker through logging. Under overload, logs may be dropped while service state/counters continue to update; the dashboard displays the drop count. Configured passwords, credential fields and terminal control characters are redacted/sanitized before logging. Full incoming print payloads are recorded in detailed logs with credentials redacted. Pairing codes and configured API keys are never logged.

See [the terminal dashboard design and implementation notes](docs/terminal-dashboard.md) for architecture and validation details.

## Local printer settings

1. Open the dashboard and press **P**.
2. Windows queues are discovered asynchronously with native `EnumPrintersW` (local and connected printers). On Printer name, press **Enter** to open the dropdown, choose a queue with **↑/↓**, then press **Enter** to confirm. Ports, the Windows default and the current queue are marked. Press **R** to refresh after adding/removing a printer. No queue is automatically selected, including virtual/default printers. Scanning, empty and error states are displayed; a missing saved queue remains visible as **Not Installed**. Discovery on macOS/Linux displays an unsupported-platform message; dry-run rendering remains available.
3. Set paper width in **character columns**, usually `42` (valid range 10–200). This is not a millimeter measurement.
4. Enter the legacy `OFFSITE` value, usually `8` (valid range 0–200). It is saved for compatibility but is **not currently applied by the renderer**; saving it does not change invoice padding/layout.
5. Use **Tab / Shift+Tab** to change fields, **Ctrl+U** to clear a numeric field, and **Enter** on the last field or **Ctrl+S** to save. **Esc** closes an open dropdown without applying its highlighted choice; when the dropdown is closed, Esc discards unsaved edits and returns to the dashboard. A saved name is preserved until explicitly changed. Saving requires an installed choice and a successful `OpenPrinterW` validation; failure preserves the previous profile. Queue names, including Unicode and spaces, are stored exactly.

The printer name is displayed in **DEVICE STATUS**. Paper width, OFFSITE and the profile source are shown under **D — Details**. A successful save applies to subsequent print calls; an invoice already rendering/submitting keeps its captured settings. No restart is required. Saving a name triggers a status lookup for that Windows printer. Status comes from the spooler/driver and does not verify physical paper output.

Settings are stored in `printer_settings` inside the existing `<data-dir>/state.json`, alongside the unchanged UUID/job history/outbox. They survive restarts and are independent for each cashier/data directory. Configure once in interactive mode before running the same installation headlessly. Defaults before the first save are no selected queue (`not_configured`), paper width `42`, and OFFSITE `8`, with legacy env/XML fallback support. Existing saved names remain unchanged even when unavailable; use **P** to select an installed queue.

A failure before state replacement keeps the previous profile active. If replacement succeeds but disk durability cannot be confirmed, the applied profile is kept consistent with the local file and the UI warns to verify it after restart; it does not falsely report rollback or confirmed persistence. Do not manually edit/delete the shared state file.

## Installing Garuda on a client Windows PC

Give the client the versioned installer, for example **`dist/garuda-print-agent-setup-v1.0.1.exe`**. The client does not need Go, a source checkout, or a separate `.env` file. The installer targets Windows 10/11 x64, uses built-in Windows PowerShell/Windows Forms, and installs for the current user without administrator privileges. Install the printer's Windows driver separately.

1. Run `garuda-print-agent-setup-<version>.exe` as the Windows user who will run Garuda.
2. Enter the WSS broker URL, MQTT username/password and device name. The broker URL defaults to `wss://mqtt-gmv.rancangapp.com:443/mqtt`. Credentials are not included in the installer.
3. Optionally enter both the HTTPS website URL and the pairing API key, or leave both empty.
4. Click **Instal**, then open **Garuda Print Agent** using the Desktop or Start Menu shortcut. Select the installed printer with **P**. MQTT credentials are used when the application starts; installation does not test live authentication.

The installer automatically creates `Garuda Print Agent.lnk` on the installing user's Windows Desktop, including a Desktop redirected to OneDrive. It verifies that the shortcut exists and points to the installed executable before reporting installation success.

Application files are installed at `%LOCALAPPDATA%\Programs\Garuda Print Agent`. The installer writes UTF-8 configuration to `%APPDATA%\GMVPrintAgent\.env`, with password fields masked in the wizard and file access limited to the installing Windows user and SYSTEM. The file contains plaintext credentials; do not share it. Credentials are not passed as command-line arguments or embedded in the release executable.

For updates or configuration changes, select **Exit Application** in the System Tray and rerun the installer. Existing settings prefill the form, including masked passwords. Older `%APPDATA%\GarudaPrintAgent\.env` settings are merged into `%APPDATA%\GMVPrintAgent\.env` after a successful save; values already in the GMV file take priority. The old configuration file is then removed, along with its folder if empty. Other files in the old folder are retained. The existing default device-state directory remains `%APPDATA%\GMVPrintAgent` to preserve Device ID, jobs and printer settings. Legacy `AGENT_DATA_DIR` settings continue to apply. Never copy another PC's device state into an installation.

**Run GMV Print Agent automatically when Windows starts** is checked on a fresh installation. It registers the **GMV Print Agent** task under `\GMVPrintAgent-<user-SID>\`, with a logon trigger delayed 30 seconds, Interactive User/standard privileges, a one-minute failure restart interval (999 attempts), unlimited runtime, Ignore New instance policy and battery operation enabled. No network prerequisite is imposed. Upgrades retain the prior task's enabled state; unchecking the box removes the task. Registration updates the executable and working directory using the actual installation folder. An elevated installer first relaunches under the desktop user's token/environment. If launch-after-install is checked, an enabled startup task also owns that first launch.

Uninstall from **Settings → Apps → Garuda Print Agent** or the Start Menu uninstall shortcut. After confirmation, uninstall removes the startup task, requests graceful shutdown of the existing agent with `-request-exit`, and waits for it to exit before deleting files. It then removes program files, shortcuts, and the `GMVPrintAgent` and `GarudaPrintAgent` folders in this user's Roaming and Local AppData, including configuration, Device ID, job history, printer settings and installer logs. Reinstalling creates a new Device ID. A custom `AGENT_DATA_DIR` outside these folders is not removed.

### Building the installer on the developer machine

Build dilakukan di komputer developer (macOS atau Linux), bukan di PC client. Siapkan Go sesuai versi minimum pada `go.mod` (1.24.8 atau lebih baru) dan jalankan perintah berikut dari direktori utama repository:

```sh
# Cek Go yang terpasang.
go version

# Pada checkout baru tanpa folder vendor, unduh dependency terlebih dahulu.
go mod download

# Build aplikasi Windows beserta installernya.
sh scripts/build_windows_installer.sh
```

Jika folder `vendor` sudah tersedia, langkah `go mod download` bisa dilewati. Tidak perlu memasang Inno Setup, NSIS, Wine, atau PowerShell di komputer developer untuk melakukan build.

Script membaca **hanya `APP_VERSION`** dari `.env` di direktori utama repository. Contoh dengan `APP_VERSION=v1.0.1`, hasil build adalah:

```text
dist/garuda-print-agent-setup-v1.0.1.exe
```

Untuk rilis berikutnya, ubah `APP_VERSION` di `.env`, lalu jalankan perintah build yang sama. Argumen versi opsional dapat menimpa nilai `.env`, misalnya `sh scripts/build_windows_installer.sh v1.0.2`. Jika versi tidak diisi melalui argumen maupun `.env`, default-nya `v1.0.0`. Nama file selalu huruf kecil dan mencantumkan versi; build dengan versi yang sama menimpa file versi tersebut, sementara versi lain tetap tersimpan.

Kirim **hanya file installer tersebut** ke PC client Windows 10/11 x64. Client menjalankannya, mengisi server MQTT, username, password dan nama perangkat, lalu klik **Instal**. Website dan API key pairing bisa diisi bersama jika diperlukan. Setelah selesai, buka shortcut Garuda dan tekan **P** untuk memilih printer. PC client tidak perlu Go, source code, atau proses build.

The script builds the agent for Windows amd64 and embeds it with the installation wizard. It uses vendored dependencies when available, otherwise the module cache/downloads. Only `APP_VERSION` is read from the developer's `.env`; credentials and device state are not included. Generated payload files are cleaned up after the build. MQTT credentials are entered during installation and saved to `%APPDATA%\GMVPrintAgent\.env` on the client.

Configuration-discovery tests run with `go test ./infrastructure/config`. With PowerShell available, `pwsh -NoProfile -File scripts/test_windows_installer.ps1` parses both wizard scripts and tests URL validation and special-character credential serialization without opening the installer or connecting to a broker.

Before distributing a release, smoke-test on Windows with a user profile whose path contains spaces:

- Cancel the form and confirm no application/configuration has been installed.
- Confirm empty credentials, non-WSS broker URLs and an incomplete website/API-key pair are rejected.
- Install using credentials containing spaces, quotes, `=`, `$`, backslashes and Unicode; verify the configured credentials connect successfully and the saved `.env` has no UTF-8 BOM.
- Launch using each shortcut, select a printer with **P**, restart, and confirm the same Device ID and printer selection.
- Rerun setup while Garuda is open and confirm it requests closing the agent; then close it, update and verify the Device ID is unchanged.
- Confirm an existing legacy machine `.env` cannot override the new Garuda credentials.
- Uninstall and reinstall, confirming shortcuts/app entries and application AppData folders are removed, and a new Device ID is created.

Windows Forms, ACLs, shortcut creation, uninstall registration and physical printing require Windows verification; cross compilation on macOS alone does not verify these operations.

### Jika installer tidak menampilkan jendela

Launcher menjalankan PowerShell dengan `CREATE_NO_WINDOW` untuk meniadakan konsol tanpa meminta Windows menyembunyikan formulir instalasi. Kegagalan startup ditampilkan melalui dialog Windows dari launcher, termasuk jika Windows Forms gagal dimuat.

Log tahapan startup ada di `%LOCALAPPDATA%\GarudaPrintAgent\installer.log`. Tekan **Win + R**, masukkan path tersebut, lalu Enter. Log diperbarui pada setiap percobaan dan mencatat tahap seperti `bootstrap-start`, `payload-ready`, `wizard-starting`, `forms-loaded` dan `form-shown`. Error dicatat sebagai jenis exception dan nomor baris; password, API key dan isi exception tidak dicatat.

Jika file log belum dibuat setelah installer dijalankan, executable mungkin belum berhasil memulai. Periksa apakah file selesai disalin/diunduh dan lihat riwayat blokir pada Windows Security. Jika log ada tetapi formulir belum muncul, gunakan tahap terakhir di log untuk diagnosis.

Pengembang yang memakai Windows dengan desktop interaktif dapat menjalankan `go test ./cmd/installer -run TestWizardLaunchDisplaysGUI -count=1`. Test ini membuka dan menutup formulir Windows Forms sungguhan melalui launcher, lalu memeriksa visibilitas jendelanya; test ini tidak melakukan instalasi atau menghubungi MQTT.

## Building a portable Windows executable from macOS

Both Intel and Apple Silicon Macs can build a Windows 64-bit executable:

```bash
go mod vendor
GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags '-H=windowsgui' -o garuda-print-agent.exe ./cmd/printer
```

Windows amd64 builds automatically embed the application logo from the checked-in `cmd/printer/rsrc_windows_amd64.syso` resource. This also applies to `scripts/build_with_secrets.sh`; no extra tool is needed for normal builds. The original logo is in `assets/app-icon.png`, with Windows icon sizes from 16 to 256 pixels in `assets/app.ico`.

After replacing `assets/app.ico`, regenerate the resource from the repository root using [rsrc](https://github.com/akavel/rsrc), then rebuild:

```bash
go run github.com/akavel/rsrc@v0.10.2 -ico assets/app.ico -arch amd64 -o cmd/printer/rsrc_windows_amd64.syso
```

Copy the executable and configured `.env` into the same folder on the Windows cashier computer. Install the printer, start the agent and use **P** to select its exact Windows printer name. Start it from that folder using PowerShell:

```powershell
.\garuda-print-agent.exe
```

A native macOS build is also available for dry-run testing:

```bash
go mod vendor
go build -mod=vendor -o printer ./cmd/printer
./printer -dry-run
```

Physical printing on macOS/Linux is not implemented. Startup requires `-dry-run` or `DRY_RUN=true` on those platforms. The Windows spooler adapter is excluded from their builds, while the invoice renderer and MQTT lifecycle remain available.

For legacy deployments, `sh scripts/build_with_secrets.sh .env` still produces `clientMidasPrinter.exe` with embedded configuration. This embeds credentials in the binary; prefer runtime configuration and Windows Credential Manager for new installations. Never embed or distribute an existing `state.json` or a shared device data directory.

## MQTT jobs and device monitoring

| Topic | Agent action |
| --- | --- |
| `gmv/printer/{device_id}/print` | Subscribe at QoS 1, exact device topic only |
| `gmv/printer/{device_id}/ack` | Publish durable processing results at QoS 1 |
| `gmv/printer/{device_id}/status` | Publish retained online/offline status, including an offline LWT |
| `gmv/printer/{device_id}/heartbeat` | Publish device information every 15 seconds by default |

Use a new unique `job_id` for every intentional print, the correct target `device_id`, `action: "print"`, and the complete existing invoice under `payload`. Flat invoice fields alongside the routing metadata are also accepted. A command containing only an invoice reference cannot print until an invoice-fetch service exists. Publishers must use QoS 1 and retain=false.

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
    "detail_order": [],
    "header": {"title": "INVOICE PEMBELIAN"}
  }
}
```

Jobs run serially. Identity, queue, deduplication history and outgoing acknowledgements survive restarts. A repeated job ID never triggers a reprint. Restarting during `processing` produces `uncertain` and requires manual reconciliation. Windows spooler acceptance produces `submitted`, not verified physical `success`. Offline startup and lost connections use bounded exponential retries; reconnect restores the subscription. Laravel must remain the authoritative queue because MQTT clean sessions do not preserve commands sent while the agent is offline.

During migration, metadata-free legacy invoices are accepted on the new device topic with `ALLOW_LEGACY_PAYLOAD=true`. Their canonical JSON hash is used for deduplication; identical legacy payloads cannot be intentionally reprinted without adopting an explicit new job ID. Merchant-based subscriptions are removed.

See [the MQTT contract](docs/mqtt-contract.md) for validation limits, all acknowledgement statuses, retained-message behavior, reconnect timing and broker ACL expectations. See [the browser pairing API contract](docs/pairing-contract.md) for the single GET endpoint used to retrieve the paired browser count. No local pairing code is generated.

## Testing two independent agents safely

Use two terminals and separate temporary data directories. Ensure both agents run in dry-run mode. They can share broker credentials during migration, while receiving different persistent UUIDs and subscriptions.

Terminal A:

```bash
go run -mod=vendor ./cmd/printer -dry-run -data-dir /tmp/gmv-agent-a -device-name TEST-KASIR-A
```

Terminal B:

```bash
go run -mod=vendor ./cmd/printer -dry-run -data-dir /tmp/gmv-agent-b -device-name TEST-KASIR-B
```

On Windows, use separate Windows user sessions for two agents: the named mutex deliberately prevents two instances in the same user session, even with different data directories. `-data-dir` still takes precedence over `AGENT_DATA_DIR` in `.env`.

1. Copy each Device ID from its startup log. Both should reach MQTT online using different subscriptions.
2. In a WSS-capable MQTT test client, use the configured broker credentials, subscribe to each device's status/heartbeat/ack topics, and publish the sample command to A's `/print` topic after replacing `device_id` with A's UUID. Use QoS 1 and retain=false. A should report `received`, `processing`, then `submitted` with a **DRY RUN** message. B must not process the job.
3. Publish the exact same command again. A should report `duplicate` without another rendering/submission. Stop and restart A with the same directory and repeat; deduplication must still hold.
4. Send A's command to B's `/print` topic. B must reject its mismatched Device ID. Try an invalid action and a retained replay; neither may print.
5. Interrupt network access, then restore it. Each agent should remain running and reconnect/resubscribe automatically. Verify periodic heartbeats, retained online status and offline status after Ctrl+C. Abruptly terminating an agent tests the broker's LWT after connection-loss detection.

Automated tests use temporary state, mock printers and an in-process TLS/WebSocket MQTT peer. They do not load the project's `.env`, contact production MQTT or access a physical printer:

```bash
go mod vendor
go test -mod=vendor -race ./...
go vet -mod=vendor ./...
GOOS=windows GOARCH=amd64 go build -mod=vendor -o /tmp/gmv-print-agent.exe ./cmd/printer
```

These tests cover identity persistence/isolation, process locks, queued payload recovery, durable deduplication/outbox, crash recovery, payload rejection, serialized processing, spool outcome semantics, WSS certificate verification, two-device routing, reconnect/resubscribe, heartbeat/backlog behavior, offline startup, graceful status and pairing state. Actual Windows printer output, Windows Credential Manager and production broker behavior require deployment validation.

## Project structure

```text
cmd/printer/                    Console startup and graceful shutdown
application/                    Existing invoice renderer and durable job worker
application/pairing/            Future backend interface and pairing state
domain/                         Existing invoice types and job/acknowledgement models
infrastructure/config/          Environment/XML and agent configuration
infrastructure/credentials/     Windows Credential Manager reader
infrastructure/escpos/          Portable ESC/POS encoder and image loading
infrastructure/localstate/      Persistent UUID, job history/outbox and OS process lock
infrastructure/mqttclient/      Verified WSS lifecycle, device subscription and monitoring
infrastructure/spooler/         Windows spool submission and portable dry-run renderer
internal/monitor/               Runtime events, bounded state and rotating JSON logs
internal/ui/                    Responsive Bubble Tea/Lip Gloss dashboard and controls
docs/                           Architecture, MQTT contract and pairing contract
```

## Troubleshooting

- Connection retries: verify the WSS URL, `/mqtt` path, credentials, certificate trust and reachability of port 443. Raw TCP port 1883 configuration is no longer accepted.
- No MQTT online log: verify that the account's ACL grants QoS 1 subscription to this exact device's `/print` topic; online is published only after subscription confirmation.
- Cannot lock data directory: another process is using the same installation. Choose a separate data directory for another agent; stale lock files are harmless because the OS releases the actual lock on process exit.
- Corrupt/unwritable state: stop and inspect the data directory or restore a consistent backup; do not discard history and automatically retry possibly submitted jobs.
- `uncertain` outcome: inspect the printer/spooler and the invoice before issuing an intentional new job ID.
- Printer status: `not_configured` means no queue selected; `not_installed` means Windows rejected the configured queue name. Access/API failures report `unknown` with the Windows error in logs. `offline`, `paper_out`, `paper_jam`, `paused`, and `error` reflect driver flags. `ready` means the queue reports no fault, without verifying physical output. See [printer status details](docs/printer-status.md).
- `open printer` failure: open **P** and ensure the saved printer name exactly matches the installed Windows printer name.
- Clipped images: adjust the existing `PrintImageURLScaled` target width in `application/print_invoice.go`; the default is 200 dots. No invoice layout changes are included in this refactor.

## License

Use this project as needed. If you plan to publish it, add a license of your choice.

### Browser pairing configuration

Set these values in the agent `.env`, using the same API key configured in the backend:

```dotenv
WEB_URL=http://localhost:8000
PRINTER_AGENT_API_KEY=your-backend-api-key
```

`WEB_URL` is the website base URL, without `/api/v1`; a deployment subdirectory is preserved. HTTPS is required except for HTTP on localhost/loopback during development. Both values must be set together; leave both empty to disable API polling. Restart the agent after changing them. Checks use the agent's persistent Device ID and run independently of MQTT and the print worker, including dry runs. Successful responses update `Paired browsers`; Details shows the backend's last check time. Reconnect (R) also requests an immediate pairing check, including a manual retry after 401/403; server rate limits still apply. On 401/403, automatic polling stops. Restart the agent to load changed credentials. On 429, the next check respects `Retry-After`; other failures retry after 30 seconds. Failures retain the previous count as stale and never imply zero browsers.
