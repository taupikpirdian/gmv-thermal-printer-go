# Garuda Windows installer

The client installs a prebuilt Windows application without Go or a build step. The user chose to enter MQTT configuration during installation.

The installer is a single `garuda-print-agent-setup-<version>.exe`, built on the developer's Mac using the existing Go toolchain. A small Go bootstrap embeds the Windows agent and a PowerShell 5.1 Windows Forms installation wizard. Windows 10/11 x64 provides the required PowerShell runtime. The wizard collects WSS broker URL, MQTT username/password, device name and optional website/API key for pairing. Password fields are masked; configuration is never passed on the command line.

Installation is per Windows user, without administrator privileges. Application files go under `%LOCALAPPDATA%\Programs\Garuda Print Agent`; configuration goes in `%APPDATA%\GarudaPrintAgent\.env`. Desktop and Start Menu shortcuts launch the console application. An uninstall entry removes application files and shortcuts while retaining configuration and existing device/job/printer state.

The application loads Garuda configuration after existing legacy configuration paths. Existing `%APPDATA%\GMVPrintAgent` state remains unchanged to preserve Device ID and printer settings. Upgrading prompts with existing configuration, does not distribute state, and refuses replacement while the installed agent is running.

Approaches considered: an Inno Setup installer would add a separate Windows compiler to the Mac build; a ZIP with an installation script would require the client to extract and launch scripts. The proposed Go bootstrap produces one executable with the available toolchain and uses built-in Windows components. UI execution and uninstall still require a Windows smoke test; native Go tests and cross compilation can run here.

No automatic startup, Windows service, broker account provisioning or credential embedding is included. The installer validates local input syntax, not live MQTT connectivity. Configuration is stored as a per-user plaintext `.env`; Windows account access remains its security boundary.
