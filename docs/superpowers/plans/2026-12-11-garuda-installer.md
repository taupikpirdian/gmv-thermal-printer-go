# Garuda Installer Implementation Plan

> **For agentic workers:** Implement sequentially in this session. No delegation is needed.

**Goal:** Deliver a Windows installer that collects MQTT credentials without a client-side build.

**Architecture:** Cross compile the existing agent and embed it with a PowerShell Windows Forms wizard in a Go Windows GUI bootstrap. Load installed per-user Garuda configuration after legacy paths, preserving current device state.

**Tech Stack:** Go, Windows PowerShell 5.1, Windows Forms, POSIX shell.

**Spec:** `docs/superpowers/specs/2026-12-11-garuda-installer-design.md`

## Global Constraints

- Windows 10/11 x64; no Go or separate installer compiler on the client.
- `%APPDATA%\GarudaPrintAgent\.env` is authoritative over legacy file paths.
- Preserve the existing `%APPDATA%\GMVPrintAgent` Device ID, jobs and printer settings.
- Credentials are entered during installation and never embedded in release artifacts.
- Do not change MQTT identity, routing, TLS verification or print behavior.

## Review Focus

- A moved executable must continue reading installed configuration.
- Older machine-level configuration must not override the new Garuda configuration.
- Passwords containing spaces, quotes, dollar signs and Unicode must survive `.env` serialization.
- Cancelled installation must make no persistent changes; an active agent must block upgrade.
- Uninstall must preserve user configuration and persistent device state.

### Task 1: Installed configuration discovery

Files: `infrastructure/config/dotenv.go`, `infrastructure/config/dotenv_test.go`.

- [x] Add a regression test loading conflicting legacy and Garuda files, including quoted Unicode/special-character credentials, with a different working directory.
- [x] Run the regression test and confirm the new path is initially ignored.
- [x] Add the per-user Garuda path last and document precedence.
- [x] Run config tests.

### Task 2: Installer and release artifact

Files: `cmd/installer/main_windows.go`, `cmd/installer/install.ps1`, `cmd/installer/uninstall.ps1`, `cmd/installer/payload/README.txt`, `scripts/build_windows_installer.sh`, `.gitignore`, `README.md`.

- [x] Implement the embedded bootstrap and a validated installer form with existing-setting defaults, per-user install paths, safe UTF-8 configuration writing, shortcuts and uninstall registration.
- [x] Implement uninstall that removes only installed application files and shortcuts and preserves configuration/state.
- [x] Add a Mac/Linux build script that produces `dist/garuda-print-agent-setup-<version>.exe` and reads only `APP_VERSION` from developer `.env`.
- [x] Document developer build, client install, update/uninstall and Windows smoke tests.
- [x] Run Go tests, shell syntax checks and Windows cross compilation; inspect the produced PE artifact.
- [x] Report Windows-only UI checks that cannot execute on this Mac.

## Verification results

- Configuration tests: 8 passed, including installed-file precedence, special-character passwords and changed working directories.
- PowerShell parser and helper tests passed using the portable developer PowerShell runtime. These cover both script syntaxes, URL restrictions, UTF-8 without BOM, quoted password serialization and newline/NUL injection rejection.
- A fixture written by the actual PowerShell serialization helper was read by Go's `LoadDotEnv`; the username and password matched exactly.
- Windows cross compilation and Windows-targeted `go vet` passed. The resulting setup is a 16 MiB Windows x64 GUI PE executable. Generated payload files were removed by the build cleanup.
- Shell syntax and `git diff --check` passed.
- Full Go suite: 177 passed, 1 failed. `TestDryRunRendersExistingInvoiceWithoutSpooler` expects `Authorized Money Changer`, which is absent from the existing invoice output. The same failure was reproduced with the original configuration source via a Go overlay; invoice code and tests were not changed.
- Pending Windows smoke test: form rendering, local file ACLs, shortcut creation, app registration, application launch, upgrade, uninstall and real MQTT/printer operation. See the README checklist. These cannot be claimed verified by Mac cross compilation or portable PowerShell helper tests.
