package bluetooth

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// OPPServiceUUID is the standard Bluetooth Classic OBEX Object Push Profile UUID (0x1105).
const OPPServiceUUID = "00001105-0000-1000-8000-00805f9b34fb"

// AdapterInfo describes the local host Bluetooth Classic radio.
type AdapterInfo struct {
	OS                   string `json:"os"`                    // "windows" | "linux" | "mock"
	BackendName          string `json:"backend_name"`          // e.g. "Windows Win32 bthprops + Winsock2 AF_BTH" or "Ubuntu BlueZ D-Bus + Linux AF_BLUETOOTH"
	Available            bool   `json:"available"`
	HardwarePresent      bool   `json:"hardware_present"`      // true if physical BT dongle/chip exists even when radio is turned OFF
	HardwareName         string `json:"hardware_name,omitempty"` // PnP / HCI hardware name (e.g. "Realtek Wireless Bluetooth Adapter")
	WakeSupported        bool   `json:"wake_supported"`        // true if Bluetooth Studio can auto-wake the radio when OFF
	PowerState           string `json:"power_state"`           // "on" | "off" | "not_found"
	Address              string `json:"address"`               // AA:BB:CC:DD:EE:FF
	PresentedName        string `json:"presented_name"`        // Name remote phone sees during pairing/inquiry
	SystemName           string `json:"system_name"`           // Underlying hardware/hostname
	CanRenameLive        bool   `json:"can_rename_live"`       // true on Ubuntu/BlueZ (Adapter1.Alias), false on Windows (OS computer name)
	RenameNote           string `json:"rename_note,omitempty"` // Clear explanation of OS behavior
	Connectable          bool   `json:"connectable"`
	Discoverable         bool   `json:"discoverable"`
	DiscoverableTimeoutS uint32 `json:"discoverable_timeout_s"`
	Manufacturer         string `json:"manufacturer,omitempty"`
}

// DeviceInfo represents a discovered or paired Bluetooth Classic device.
type DeviceInfo struct {
	Address           string   `json:"address"` // AA:BB:CC:DD:EE:FF
	Name              string   `json:"name"`
	ClassOfDevice     string   `json:"class_of_device,omitempty"`
	Paired            bool     `json:"paired"`
	Authenticated     bool     `json:"authenticated"`
	Connected         bool     `json:"connected"`
	Trusted           bool     `json:"trusted"`
	RSSI              *int16   `json:"rssi,omitempty"`
	SupportsOPP       *bool    `json:"supports_opp,omitempty"`
	OPPChannel        int      `json:"opp_channel,omitempty"`
	LastSeen          string   `json:"last_seen,omitempty"`
	UUIDs             []string `json:"uuids,omitempty"`
	IsLikelyDumbPhone bool     `json:"is_likely_dumb_phone"`
	DumbPhoneReason   string   `json:"dumb_phone_reason,omitempty"`
}

// ClassifyDumbPhone tags devices likely to be Nokia / feature / dumb phones based on name, CoD, and OPP support.
func ClassifyDumbPhone(d *DeviceInfo) {
	nameLower := strings.ToLower(strings.TrimSpace(d.Name))
	reasons := make([]string, 0, 3)

	for _, kw := range []string{"nokia", "225", "3210", "105", "110", "215", "235", "s30+", "feature", "kosher", "qin", "cat b", "sonim"} {
		if strings.Contains(nameLower, kw) {
			reasons = append(reasons, "name matches "+kw)
			break
		}
	}
	// Major Device Class 0x0200 = Phone (e.g. 0x5A020C Smartphone / 0x5A0204 Cellular)
	codUpper := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(d.ClassOfDevice), "0X"))
	if len(codUpper) >= 4 {
		// bits 8..12 = Major Device Class; 02xx in hex means Phone
		if strings.HasSuffix(codUpper[:len(codUpper)-2], "02") {
			reasons = append(reasons, "Phone CoD ("+d.ClassOfDevice+")")
		}
	}
	if d.SupportsOPP != nil && *d.SupportsOPP {
		reasons = append(reasons, "OPP 0x1105 confirmed")
	}
	if len(reasons) > 0 {
		d.IsLikelyDumbPhone = true
		d.DumbPhoneReason = strings.Join(reasons, " · ")
	}
}

// PairOptions configures a Bluetooth Classic pairing attempt.
type PairOptions struct {
	Address     string `json:"address"`
	PIN         string `json:"pin"`          // Legacy PIN (default "0000")
	RequireMITM bool   `json:"require_mitm"` // false = btserver default (allows SSP Just Works / auto-echo)
	AutoAccept  bool   `json:"auto_accept"`  // true = accept SSP confirmation in-process without OS popup
	Trust       bool   `json:"trust"`        // Linux BlueZ: mark device Trusted so inbound OPP doesn't re-prompt
	TimeoutSec  int    `json:"timeout_sec"`  // default 30s
}

// PairResult captures the detailed outcome of a pairing attempt.
type PairResult struct {
	Success       bool   `json:"success"`
	Address       string `json:"address"`
	DeviceName    string `json:"device_name,omitempty"`
	Method        string `json:"method"`         // "SSP" | "PIN" | "AlreadyPaired" | "Unknown"
	PresentedName string `json:"presented_name"` // Local adapter name presented to phone
	PasskeyShown  string `json:"passkey_shown,omitempty"`
	Message       string `json:"message"`
	DurationMs    int64  `json:"duration_ms"`
}

// LinkKeyInfo reports inspection of the OS-stored Bluetooth Classic link key.
type LinkKeyInfo struct {
	Address   string `json:"address"`
	Available bool   `json:"available"`
	Source    string `json:"source"`
	KeyHex    string `json:"key_hex,omitempty"`
	Note      string `json:"note,omitempty"`
}

// InboundConn is an accepted RFCOMM connection from a remote phone.
type InboundConn struct {
	RemoteMAC string
	Stream    io.ReadWriteCloser
}

// Backend is the strictly separated OS abstraction for Bluetooth Classic (BR/EDR) + RFCOMM OPP.
// Windows (backend_windows.go) and Ubuntu/Linux (backend_linux.go) implement this independently.
type Backend interface {
	// Name returns the backend identifier.
	Name() string
	// GetAdapterInfo returns local Bluetooth Classic radio status and presented name.
	GetAdapterInfo(ctx context.Context) (AdapterInfo, error)
	// SetPresentedName changes the local Bluetooth name shown to phones during pairing.
	// On Ubuntu/BlueZ this updates Adapter1.Alias live; on Windows it explains the OS limitation.
	SetPresentedName(ctx context.Context, name string) (AdapterInfo, error)
	// SetRadioMode toggles connectable/discoverable modes (never uses BLE).
	SetRadioMode(ctx context.Context, connectable, discoverable bool) (AdapterInfo, error)
	// RecoverRadio attempts OS-specific radio recovery (soft power-on / PnP or rfkill/hciconfig).
	RecoverRadio(ctx context.Context) (string, error)
	// DiscoverClassic runs a Bluetooth Classic BR/EDR inquiry scan.
	DiscoverClassic(ctx context.Context, durationSec int) ([]DeviceInfo, error)
	// ListPaired returns OS-paired Bluetooth Classic devices.
	ListPaired(ctx context.Context) ([]DeviceInfo, error)
	// Pair initiates Classic pairing with configurable PIN / SSP / MITM / auto-accept.
	Pair(ctx context.Context, opts PairOptions) (PairResult, error)
	// Unpair removes the OS bond for the given device MAC.
	Unpair(ctx context.Context, mac string) error
	// ProbeOPPChannel queries SDP for the device's OBEX Object Push (0x1105) RFCOMM channel.
	ProbeOPPChannel(ctx context.Context, mac string) (int, error)
	// InspectLinkKey inspects (read-only) whether a Classic link key exists in OS storage.
	InspectLinkKey(ctx context.Context, mac string) (LinkKeyInfo, error)
	// DialOPP opens a raw Bluetooth Classic RFCOMM stream to the phone's OPP service (channel=0 => SDP lookup).
	DialOPP(ctx context.Context, mac string, channel int) (io.ReadWriteCloser, error)
	// StartOPPListener binds a Bluetooth Classic RFCOMM + SDP (0x1105) listener for Phone -> PC pushes.
	StartOPPListener(ctx context.Context, onConn func(InboundConn)) error
	// StopOPPListener stops the inbound OPP listener if active.
	StopOPPListener() error
}

// NormalizeMAC formats a Bluetooth address into uppercase colon-separated AA:BB:CC:DD:EE:FF.
func NormalizeMAC(raw string) (string, error) {
	clean := strings.ToUpper(strings.TrimSpace(raw))
	clean = strings.ReplaceAll(clean, ":", "")
	clean = strings.ReplaceAll(clean, "-", "")
	clean = strings.ReplaceAll(clean, " ", "")
	if len(clean) != 12 {
		return "", fmt.Errorf("invalid Bluetooth MAC %q (expected 12 hex chars)", raw)
	}
	if _, err := hex.DecodeString(clean); err != nil {
		return "", fmt.Errorf("invalid Bluetooth MAC %q: %w", raw, err)
	}
	return fmt.Sprintf("%s:%s:%s:%s:%s:%s",
		clean[0:2], clean[2:4], clean[4:6], clean[6:8], clean[8:10], clean[10:12]), nil
}

// ParseMACBytes parses a MAC string into 6 bytes (big-endian display order: b[0] is MSB).
func ParseMACBytes(raw string) ([6]byte, error) {
	var out [6]byte
	norm, err := NormalizeMAC(raw)
	if err != nil {
		return out, err
	}
	b, err := hex.DecodeString(strings.ReplaceAll(norm, ":", ""))
	if err != nil {
		return out, err
	}
	copy(out[:], b)
	return out, nil
}
