#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BTSTUDIO_UPDATE_URL:-https://ironbit.shmuky.dev/releases/bluetooth-studio}"
CHANNEL="${BTSTUDIO_UPDATE_CHANNEL:-stable}"
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH_RAW" >&2; exit 1 ;;
esac
PLATFORM="linux-${ARCH}"

echo "Installing Bluetooth Studio (${PLATFORM}, channel=${CHANNEL}) from ${BASE_URL} ..."
MANIFEST="$(curl -fsSL -A "BluetoothStudio-Installer/1.0" "${BASE_URL}/${CHANNEL}/manifest.json")"
VER="$(echo "$MANIFEST" | jq -r '.version')"
ART_URL="$(echo "$MANIFEST" | jq -r ".artifacts[\"${PLATFORM}\"].url")"
ART_SHA="$(echo "$MANIFEST" | jq -r ".artifacts[\"${PLATFORM}\"].sha256")"

if [[ -z "$ART_URL" || "$ART_URL" == "null" ]]; then
  echo "No artifact for ${PLATFORM} in manifest ${VER}" >&2
  exit 1
fi

INSTALL_DIR="${HOME}/.local/bin"
mkdir -p "$INSTALL_DIR"
TMP_BIN="$(mktemp)"
curl -fsSL -A "BluetoothStudio-Installer/1.0" "$ART_URL" -o "$TMP_BIN"

GOT_SHA="$(sha256sum "$TMP_BIN" | awk '{print $1}')"
if [[ "${GOT_SHA,,}" != "${ART_SHA,,}" ]]; then
  rm -f "$TMP_BIN"
  echo "SHA-256 mismatch! Expected ${ART_SHA}, got ${GOT_SHA}" >&2
  exit 1
fi

chmod +x "$TMP_BIN"
mv "$TMP_BIN" "${INSTALL_DIR}/btstudio"

# Install Ubuntu .desktop launcher
APP_DIR="${HOME}/.local/share/applications"
mkdir -p "$APP_DIR"
cat > "${APP_DIR}/bluetooth-studio.desktop" <<EOF
[Desktop Entry]
Name=Bluetooth Studio
Comment=Dumb-Phone Bluetooth Classic & OBEX OPP Lab
Exec=${INSTALL_DIR}/btstudio
Terminal=false
Type=Application
Categories=Development;Utility;
EOF

echo "Installed Bluetooth Studio v${VER} to ${INSTALL_DIR}/btstudio"
echo "Note: Ensure BlueZ is installed (sudo apt install bluez) and ~/.local/bin is in PATH."
