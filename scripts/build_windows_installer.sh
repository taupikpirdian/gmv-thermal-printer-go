#!/bin/sh
set -eu

# Build on the developer machine. Read only APP_VERSION from .env; never embed credentials.
ROOT_DIR="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT_DIR"
VERSION="${1:-}"
if [ -z "$VERSION" ] && [ -f .env ]; then
  # Parse this one value as data. Never source/execute a credential file.
  VERSION=$(awk '
    /^[[:space:]]*(export[[:space:]]+)?APP_VERSION[[:space:]]*=/ {
      value = $0
      sub(/^[^=]*=/, "", value)
      sub(/^[[:space:]]*/, "", value)
      sub(/[[:space:]]*$/, "", value)
      first = substr(value, 1, 1)
      last = substr(value, length(value), 1)
      if (length(value) >= 2 && first == last && (first == "\"" || first == sprintf("%c", 39))) {
        value = substr(value, 2, length(value) - 2)
      }
      version = value
    }
    END { print version }
  ' .env)
fi
VERSION="${VERSION:-v1.0.0}"
if ! printf '%s\n' "$VERSION" | LC_ALL=C grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$'; then
  echo 'Usage: sh scripts/build_windows_installer.sh [v1.0.0]' >&2
  exit 1
fi
FILE_VERSION=$(printf '%s' "$VERSION" | LC_ALL=C tr '[:upper:]' '[:lower:]')
OUTPUT="dist/garuda-print-agent-setup-$FILE_VERSION.exe"

mkdir -p dist cmd/installer/payload
trap 'rm -f cmd/installer/payload/garuda-print-agent.exe cmd/installer/payload/app.ico cmd/installer/rsrc_windows_amd64.syso' EXIT HUP INT TERM
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
MOD_MODE=readonly
if [ -d vendor ]; then
  MOD_MODE=vendor
fi

echo "Building Garuda Print Agent $VERSION for Windows x64..."
go build -mod="$MOD_MODE" -trimpath -ldflags "-H=windowsgui" -o cmd/installer/payload/garuda-print-agent.exe ./cmd/printer
cp assets/app.ico cmd/installer/payload/app.ico
# Reuse the application's checked-in Windows icon resource for the setup binary.
cp cmd/printer/rsrc_windows_amd64.syso cmd/installer/rsrc_windows_amd64.syso
go build -mod="$MOD_MODE" -trimpath \
  -ldflags "-H=windowsgui -X main.version=$VERSION" \
  -o "$OUTPUT" ./cmd/installer
echo "Installer: $ROOT_DIR/$OUTPUT"
