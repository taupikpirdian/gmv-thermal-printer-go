# Go Thermal Printer (ESC/POS) — EPSON TM-U220

A Go application for printing receipts and images to thermal printers using ESC/POS. The architecture follows Domain-Driven Design (DDD) and Clean Architecture. Input data is received via MQTT, with configuration loaded from environment variables and a fallback to `setting.xml`.

Tested with an EPSON TM-U220 printer on Windows.

## Features

- ESC/POS text and image printing (8-dot mode), compatible with the TM-U220
- Image scaling and padding for narrow receipt paper
- MQTT subscriptions for receiving JSON payloads and printing immediately
- A simple `.env` loader with no external dependencies
- Configuration fallback to `setting.xml` for compatibility with the legacy application
- Structured logging at startup and when MQTT messages arrive

## Project Structure

```
cmd/printer/               Application entrypoint
application/               Use cases (PrintInvoiceUseCase)
domain/                    Entities and business utilities (formatting, wrapping)
infrastructure/escpos/     ESC/POS encoder and driver (Windows printer)
infrastructure/mqttclient/ MQTT client (Paho)
infrastructure/config/     .env and setting.xml loaders
```

## Prerequisites

- Go `1.24.8` or later (see `go.mod`)
- Windows with the printer installed in Control Panel (tested with the EPSON TM-U220)
- An accessible MQTT broker

## Configuration

Place a `.env` file in the repository root. See `.env.example` for a complete example.

Key variables:

- `MQTT_BROKER_URL` or `MQTT_HOST` + `MQTT_PORT`
- `MQTT_USERNAME` + `MQTT_PASSWORD` or `MQTT_AUTH_USERNAME` + `MQTT_AUTH_PASSWORD`
- `MQTT_TOPIC_PREFIX` and `ID_MERCHANT`, or `MQTT_TOPIC` directly
- `PRINTER_NAME`, for example: `EPSON TM-U220 Receipt`
- `PAPER_WIDTH`, default: `42`
- `OFFSITE`, horizontal padding, default: `8`

Optional `setting.xml` in the working directory:
```
<root>
  <id_merchant>...</id_merchant>
  <name_merchant>...</name_merchant>
  <printer_name>EPSON TM-U220 Receipt</printer_name>
  <size>42</size>
  <offsite>8</offsite>
</root>
```
Environment variables override the values in this file.

## Running

Build on Windows:
```
go build ./cmd/printer
```
Run the executable. After successful initialization, the terminal displays:
```
Client ready | Broker: tcp://<host>:<port> | Topic: <topic> | Printer: <printer>
```

When an MQTT message arrives, the following logs appear:
```
MQTT received | topic=<topic> | bytes=<len>
MQTT payload: { ...json... }
Parsed payload | order=<no_order> | merchant=<merchant_name>
Printer opened | name=<printer_name>
StartRawDocument OK
Image printed, performing cut
Flush OK
Pencetakan Selesai
```

## Payload Format

The application expects JSON in the following format (abbreviated):
```
{
  "merchant_name": "Midas xchange",
  "no_order": "FB202511147464",
  "tanggal": "2025-11-14",
  "detail_order": [ ... ],
  "logo": "https://.../logo.png",
  "header": { "title": "INVOICE PEMBELIAN", ... },
  "footer": { "note_id": "...", "note_en": "..." }
}
```
The entrypoint currently calls the image test use case (`ExecuteTestImage`), which only prints the image from `logo`. To print a complete receipt, update the handler to call `Execute` in `cmd/printer/main.go`.

## Image Tuning

- Adjust the image width in `application/print_invoice.go` at the `PrintImageURLScaled(payload.Logo, 200)` call. A safe range for the TM-U220 is `160–220` dots.
- Adjust left and right padding in `infrastructure/escpos/printer.go` through `addHorizontalPadding`.

## Troubleshooting

- Random characters when printing images: use 8-dot mode `ESC * 1` (the default); avoid 24-dot mode on the TM-U220.
- Clipped images: reduce `maxWidth` or increase horizontal padding (`OFFSITE`).
- `No connection could be made ... [::1]:1883`: ensure `MQTT_HOST`/`MQTT_BROKER_URL` is loaded from the environment. Use `.env` and ensure the loader is active.
- `open printer` fails: ensure `PRINTER_NAME` exactly matches the name in Control Panel.

## Building with a Custom Executable Name

- Clone the repository: `git clone https://cicd-gitlab-ee.telkomsel.co.id/homelte/ms/device/go-printer-termal.git`
- Enter the directory: `cd go-printer-termal`
- Build: `go build -o valas-print-midas.exe ./cmd/printer`

## Building for Windows from macOS

Both Intel and Apple Silicon Macs can build a Windows 64-bit (`amd64`) executable. Use Go `1.24.8` or later as specified in `go.mod`, then run the following command from the repository root:

```bash
GOOS=windows GOARCH=amd64 go build -o valas-print-midas.exe ./cmd/printer
```

Copy `valas-print-midas.exe` and your configured `.env` file into the same folder on the Windows computer. Ensure the printer is installed and `PRINTER_NAME` matches its Windows printer name. Run the executable from that folder using PowerShell:

```powershell
.\valas-print-midas.exe
```

To build with the `.env` configuration embedded in the executable, run this script from the repository root on your Mac:

```bash
sh scripts/build_with_secrets.sh .env
```

The script produces `clientMidasPrinter.exe` targeting Windows `amd64`. This executable contains the configuration and credentials from `.env`; distribute it only to authorized parties.

### macOS Limitations

The application currently cannot be built or run as a native macOS application. The `github.com/alexbrainman/printer` library depends on Windows printing APIs. Running `go build ./cmd/printer` on a Mac without targeting Windows produces a `build constraints exclude all Go files` error for `golang.org/x/sys/windows`. Printing directly from macOS requires an additional driver implementation, for example through CUPS.

## Security

- Do not commit a `.env` file containing credentials. Use `.env.example` as a reference.

## License

Use this project as needed. If you plan to publish it, add a license of your choice.
