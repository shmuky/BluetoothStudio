package bluetooth

// CapabilityItem documents a hardware-verified dumb-phone capability, quirk, or unsupported feature from btserver.
type CapabilityItem struct {
	Category string `json:"category"` // "supported" | "unsupported" | "quirk" | "limit" | "os_difference"
	Title    string `json:"title"`
	Status   string `json:"status"` // "confirmed" | "unsupported" | "caution"
	Details  string `json:"details"`
	Source   string `json:"source"`
}

// DumbPhoneKnowledgeBase returns the complete Nokia dumb-phone capability & limit reference extracted from btserver.
func DumbPhoneKnowledgeBase() []CapabilityItem {
	return []CapabilityItem{
		{
			Category: "supported",
			Title:    "Bluetooth Classic (BR/EDR) + RFCOMM + SDP",
			Status:   "confirmed",
			Details:  "Older Nokia feature phones (e.g., Nokia 3210 4G / Series 30+) communicate exclusively over Bluetooth Classic inquiry, SDP, and RFCOMM sockets.",
			Source:   "btserver/docs/architecture.md",
		},
		{
			Category: "supported",
			Title:    "OBEX 1.0 Object Push Profile (OPP, UUID 0x1105)",
			Status:   "confirmed",
			Details:  "The sole bidirectional data channel. Single file per RFCOMM connection: CONNECT (0x80) -> one or more PUT (0x02) / PUT-Final (0x82) -> DISCONNECT (0x81). Advertised SDP SupportedFormatsList = 0xFF (all formats).",
			Source:   "btserver/src/NokiaLink.Core/Transport/WindowsObexTransport.cs",
		},
		{
			Category: "supported",
			Title:    "Pairing via SSP (Secure Simple Pairing) or Legacy PIN",
			Status:   "confirmed",
			Details:  "Pairing is strictly required before the phone accepts or sends OBEX files. Nokia 3210 4G negotiates SSP (auto-echoing confirmation with requireMitmProtection=false); older phones fall back to legacy PIN (default '0000').",
			Source:   "btserver/src/NokiaLink.Core/Transport/WindowsBluetoothPairing.cs",
		},
		{
			Category: "unsupported",
			Title:    "BLE (Bluetooth Low Energy) / GATT",
			Status:   "unsupported",
			Details:  "Not used and not relevant for Classic dumb-phone file transfer. Deliberately excluded from Bluetooth Studio.",
			Source:   "btserver/docs/architecture.md",
		},
		{
			Category: "unsupported",
			Title:    "SPP (Serial Port Profile) / Custom Phone Apps",
			Status:   "unsupported",
			Details:  "Dumb phones cannot install third-party Bluetooth companion apps or open custom SPP data streams.",
			Source:   "btserver/README.md",
		},
		{
			Category: "unsupported",
			Title:    "OBEX FTP / PBAP / MAP / PAN / DUN / HFP / A2DP",
			Status:   "unsupported",
			Details:  "No remote filesystem browsing (FTP), no SMS/message push protocol (MAP), no unprompted screen-text API. Only OPP file push is reliable.",
			Source:   "btserver/src/NokiaLink.Core/Commands/Builtins/MsgCommand.cs",
		},
		{
			Category: "quirk",
			Title:    "UTF-16BE Leading BOM (U+FEFF) Required for Hebrew / Unicode Filenames",
			Status:   "confirmed",
			Details:  "Sending a UTF-16BE Name header starting with a Hebrew letter without a leading U+FEFF BOM causes the Nokia to render an unrecognized glyph for the first character only. Always prepend U+FEFF and append U+0000 unless specifically testing this bug.",
			Source:   "btserver/WindowsObexTransport.cs:594-606",
		},
		{
			Category: "quirk",
			Title:    "Mandatory OBEX Length Header (0xC3)",
			Status:   "confirmed",
			Details:  "Although optional in the OBEX 1.0 spec, omitting Length (0xC3) makes the Nokia show '0 bytes' in the accept dialog, hang the dialog, and save an empty file.",
			Source:   "btserver/WindowsObexTransport.cs:612-621",
		},
		{
			Category: "quirk",
			Title:    "2500ms Pre-Send Settle Delay After Phone Sends",
			Status:   "confirmed",
			Details:  "Pushing a reply immediately after the phone finishes an outbound transfer causes the first RFCOMM connect to time out because the phone radio hasn't settled back into connectable mode.",
			Source:   "btserver/WindowsObexTransport.cs:43-56",
		},
		{
			Category: "quirk",
			Title:    "Inter-Chunk Pacing Required (30ms Default)",
			Status:   "confirmed",
			Details:  "Blasting multi-packet OBEX PUT chunks back-to-back with 0ms delay (like .NET ObexWebRequest) overruns slower Nokia Bluetooth stacks. Default btserver pacing: 8192B chunk cap (clamped to remoteMaxPacket - overhead) with 30ms inter-chunk delay.",
			Source:   "btserver/ObexSendSettings.cs:28-58",
		},
		{
			Category: "limit",
			Title:    "Filename Length & Single-Packet Name Header Limit",
			Status:   "caution",
			Details:  "btserver caps generated titles at 40 chars (slugs at 24 chars) because some Nokia OBEX servers get flaky on long filenames. Also, an unsplit Name header + overhead must fit inside the phone's negotiated remoteMaxPacket.",
			Source:   "btserver/ReplyNaming.cs:86-127, MsgCommand.cs:39-44",
		},
		{
			Category: "limit",
			Title:    "Media & Display Constraints (Nokia 3210 4G)",
			Status:   "confirmed",
			Details:  "Plain .txt files are often unreadable or unforwardable; universal text fallback is 240x320 JPEG images (8px margin, 14pt font). Video requires 256x144 MPEG-4 / 15fps / 200kbps / mono AAC (.3gp).",
			Source:   "btserver/TextImageRenderer.cs:48-52, YtCommand.cs:83",
		},
		{
			Category: "limit",
			Title:    "Timeout & Max Deliverable Size Formula",
			Status:   "confirmed",
			Details:  "Dynamic timeout = clamp(ceil(bytes/chunkSize) * (delayMs + 150ms), 12s, 1800s). At defaults (8192B, 30ms), max deliverable size in 30 min is ~81.92 MB.",
			Source:   "btserver/ObexSendSettings.cs:132-139",
		},
		{
			Category: "os_difference",
			Title:    "Presented Computer Name During Pairing (Ubuntu vs Windows)",
			Status:   "confirmed",
			Details:  "On Ubuntu (BlueZ), Adapter1.Alias can be changed live without rebooting — letting you test exact presented names during pairing. On Windows, Bluetooth Classic has no per-peer friendly name API and follows the PC's computer name (Rename-Computer + restart).",
			Source:   "btserver/WindowsBluetoothRadioInfo.cs:9-19",
		},
	}
}
