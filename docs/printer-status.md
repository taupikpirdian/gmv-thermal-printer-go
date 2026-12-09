# USB printer status

The Windows agent reads the status of the printer selected in P — Printer Settings. Use the exact installed Windows queue name, such as `EPSON TM-U220 Receipt` or `TM-U220IIB`. Each agent still has one selected printer; no second queue or duplicate printing is introduced.

`OpenPrinterW` opens a separate read handle. `GetPrinterW` level 6 returns the `PRINTER_INFO_6.dwStatus` bitmask. If level 6 fails, the agent reads `PRINTER_INFO_2.Status` with a bounded buffer as a fallback. No printer bytes, test pages or status commands are written. Status checking does not reuse the handle that submits invoices.

Checks run at startup and every five seconds after completion, plus manual Reconnect and profile saves. Status snapshots are cached so UI rendering and MQTT heartbeats never call the Windows driver directly. Every completed observation refreshes monitor state; only changed statuses or diagnostics add log/activity entries. Logs include the queue name, status source and raw status flags; failed calls include the Winspool operation and Windows error, and a blocked call reports its timeout. A selection change resets the displayed state to unknown and discards late observations for the previous name.

| Display | Reported condition |
| --- | --- |
| `not_installed` | Windows rejects the configured printer name |
| `access_denied` | Windows refuses access to the queue |
| `offline` | Offline or not available |
| `paper_out` | Paper supply exhausted |
| `paper_jam` | Paper jam |
| `cover_open` | Door/cover open |
| `paused` | Queue paused |
| `error` | Error, user intervention, deletion or another blocking condition |
| `printing`, `busy`, `initializing` | Driver reports ongoing activity |
| `manual_feed`, `waiting`, `power_save`, `toner_low` | Other explicit spooler flags, where supported by the driver |
| `idle (spooler)` | No status bits reported; physical readiness is not verified |
| `unknown` | Unsupported platform, dry run, query failure, unknown status bit, or a query taking longer than ten seconds |

Dashboard and Details use the same status colors: green for `idle (spooler)`; cyan for `printing`, `busy`, and `initializing`; yellow for `paused`, `manual_feed`, `waiting`, `power_save`, and `toner_low`; red for `offline`, `paper_out`, `paper_jam`, `cover_open`, `error`, `not_installed`, and `access_denied`; gray for `unknown`. Green idle means the spooler reported no blocking condition, not verified physical readiness.

Blocking conditions take precedence over activity: for example offline plus printing displays offline, and paper-out plus printing displays paper_out. The exact conditions available depend on the installed EPSON driver and its bidirectional USB status support. A powered-off or unplugged device may remain idle in the queue if the driver does not report the hardware change. Do not treat a zero status mask as a physical health check or a successful printed receipt.

A driver query can block. Only one probe is in flight at a time; after ten seconds the cache becomes unknown while that same call remains pending. No additional probes accumulate. Shutdown can finish without waiting for a stuck query; its private handle is closed if the query returns, otherwise Windows releases process resources on exit. Saving settings and pressing Reconnect never run a driver call on the UI thread.

In dry run, no Windows printer is opened for status or printing. Actual USB printer behavior must be validated on Windows: select each model, check normal operation, power off/unplug, exhaust paper, pause the queue, change the selected printer and press Reconnect. Successful print submission remains submitted/unverified.

Automated tests cover flag priority, both queue names, selection changes, late-result rejection, dry-run isolation and shutdown with a blocked driver. Native tests use stand-ins; Windows builds/vet verify compilation and syscall types, not physical printer behavior.

References: [GetPrinter](https://learn.microsoft.com/en-us/windows/win32/printdocs/getprinter), [PRINTER_INFO_6](https://learn.microsoft.com/en-us/windows/win32/printdocs/printer-info-6), [OpenPrinter](https://learn.microsoft.com/en-us/windows/win32/printdocs/openprinter).
