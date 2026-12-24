# Bluetooth Studio

**Bluetooth Classic (BR/EDR) & OBEX Object Push (OPP) Experimentation Lab for Older Nokia / Dumb Phones**

Bluetooth Studio is a cross-platform desktop + CLI lab (Windows & Ubuntu, updating in tandem via IronBit's signed release channel) built specifically to test the exact Bluetooth communication limits of feature phones such as the **Nokia 3210 4G (Series 30+)** — incorporating all hardware-verified findings, defaults, and workarounds from `shmuky/btserver`.

Irrelevant protocols (BLE/GATT, A2DP, HFP, PBAP, MAP, OBEX FTP, SPP) are deliberately excluded. Everything focuses strictly on what dumb phones actually support: **Bluetooth Classic inquiry, SDP, RFCOMM, pairing (SSP & legacy PIN), and hand-rolled OBEX 1.0 Object Push (`0x1105`)**.

---

## Key Capabilities

### 1. Hand-Rolled OBEX 1.0 Transfer Lab (Exact `btserver` Defaults + Limit Knobs)
- **One-click `btserver` Defaults**: `chunk_size=8192`, `inter_chunk_delay_ms=30`, `pre_send_delay_ms=2500`, `local_max_packet=8192`, `name_encoding=utf16be_bom` (prepends `U+FEFF` + trailing NUL to avoid the Nokia Hebrew first-glyph bug), `include_length_header=true` (`0xC3`, preventing the Nokia `0 bytes` hang), dynamic timeout `[12s..1800s]`.
- **Transfer Methods**:
  - `chunked_paced` (`btserver` production method)
  - `single_shot_unpaced` (0ms delay — reproduces `ObexWebRequest` buffer overrun)
  - `single_packet_put_final` (no chunking; probes `remoteMaxPacket`)
  - `multi_file_session` (tests whether the phone supports multiple `PUT`s on one `CONNECT`)
  - `prompt_only_probe` (0-byte payload to test phone accept-prompt filename & newline rendering)
- **Header & Filename Experiments**: verbatim UTF-16BE `Name` override, BOM / no-BOM / no-NUL / omit modes, `Length` (`0xC3`) toggle & mismatch override, optional `Type` (`0x42`) MIME and `Description` (`0x05`) headers, and `DISCONNECT` toggle.
- **Synthetic Test Payloads**: 240×320 Nokia JPEG, 0-byte prompt probe, 1 KB text, 100 KB / 1 MB / 5 MB / custom-size binaries, or any local file.
- **Live Per-Packet Wire Trace**: streams every `CONNECT` / `PUT` / `PUT_FINAL` / `DISCONNECT` packet with wire bytes, body bytes, phone ACK code (`0x90`/`0xA0`/`0xC3`...), ACK latency ms (highlighting user accept-prompt pauses), and throughput KB/s.
- **Inbound OBEX OPP Receiver (Phone → PC)**: binds UUID `0x1105` so you can push files *from* the phone and inspect the exact OBEX headers and `remoteMaxPacket` the phone sends.

### 2. Strictly Separated Windows & Ubuntu Bluetooth Backends
- **Ubuntu (`internal/bluetooth/backend_linux.go`, `//go:build linux`)**:
  - Pure-Go BlueZ D-Bus (`org.bluez.Adapter1`, `Device1`, custom `Agent1` for headless PIN/SSP pairing) + Linux `AF_BLUETOOTH` / `BTPROTO_RFCOMM` sockets.
  - **Supports changing the presented computer name live** (`Adapter1.Alias`) without rebooting — ideal for testing what name appears on the phone during a pairing request.
- **Windows (`internal/bluetooth/backend_windows.go`, `//go:build windows`)**:
  - Pure-Go Win32 `bthprops.cpl` (`BluetoothRegisterForAuthenticationEx`, `BluetoothAuthenticateDeviceEx`, `BluetoothRemoveDevice`, etc.) + Winsock2 `AF_BTH` / `BTHPROTO_RFCOMM` sockets + PowerShell PnP radio recovery.
  - Honestly surfaces Windows' Classic limitation (presented name follows the PC hostname via `Rename-Computer -NewName "<name>" -Restart`).

### 3. Visible Control by AI Agents Using IronHost
Bluetooth Studio does **not** run a separate external agent protocol. AI agents already controlling the computer via **IronHost** (`exec`) simply invoke the `btstudio` CLI (with `--actor` and `--intent` and `--json`), which talks to the running desktop app over `127.0.0.1:17420`:
- Every setting change, pairing attempt, and OBEX packet **live-syncs to the visible desktop UI** via SSE (`/api/events`).
- The top banner clearly displays the active agent, command, and `--intent`.
- The user always has a one-click **Agent Control Lock** toggle and **Abort Transfer** button.
- Run `btstudio agent-guide` at any time to print the concise CLI reference for an IronHost agent.

### 4. Tandem Windows & Ubuntu Auto-Updates via Iron Releases
Both Windows and Ubuntu binaries are built and signed together into a single Ed25519-signed manifest hosted on IronBit's existing release endpoint:
- **Update Base URL**: `https://ironbit.shmuky.dev/releases/bluetooth-studio`
- **Channel Manifest**: `GET /releases/bluetooth-studio/<stable|beta>/manifest.json` + `.sig`
- Verified with Ed25519 + SHA-256 + preflight (`btstudio version`) + atomic swap (`minio/selfupdate`).

---

## Quick Start (Development)

```bash
# 1. Build embedded React UI
cd web && npm install && npm run build && cd ..

# 2. Run desktop app (add --mock to simulate a Nokia 3210 4G without Bluetooth hardware)
go run ./cmd/btstudio --mock

# 3. In another terminal (or via IronHost exec), drive it visibly:
go run ./cmd/btstudio status --json
go run ./cmd/btstudio send --mac AA:BB:CC:11:22:33 --preset nokia_jpg \
  --actor ironhost-agent --intent "Baseline 240x320 JPEG push" --json
```
