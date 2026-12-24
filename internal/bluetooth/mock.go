package bluetooth

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/obex"
)

// MockBackend simulates a local Bluetooth Classic adapter and a Nokia 3210 4G phone
// for automated tests, CI, and UI preview without physical Bluetooth hardware.
type MockBackend struct {
	mu                sync.Mutex
	adapter           AdapterInfo
	devices           map[string]*DeviceInfo
	simRemoteMaxPkt   int
	simAcceptDelayMs  int
	simRejectNoLength bool
	listenerCancel    context.CancelFunc
}

// NewMockBackend initializes a realistic simulated Nokia 3210 4G environment.
func NewMockBackend() *MockBackend {
	oppTrue := true
	rssi := int16(-52)
	return &MockBackend{
		adapter: AdapterInfo{
			OS:              "mock",
			BackendName:     "Simulated Classic BR/EDR Lab Backend (Nokia 3210 4G Emulator)",
			Available:       true,
			HardwarePresent: true,
			HardwareName:    "Simulated Realtek Bluetooth 5.3 Adapter",
			WakeSupported:   true,
			PowerState:      "on",
			Address:         "00:1A:7D:DA:71:13",
			PresentedName:   "Bluetooth-Studio-Lab",
			SystemName:      "Bluetooth-Studio-Lab",
			CanRenameLive:   true,
			RenameNote:      "Mock mode supports live adapter renaming for testing.",
			Connectable:     true,
			Discoverable:    false,
			Manufacturer:    "Simulated CSR/BlueZ",
		},
		devices: map[string]*DeviceInfo{
			"AA:BB:CC:11:22:33": {
				Address:           "AA:BB:CC:11:22:33",
				Name:              "Nokia 3210 4G (Sim)",
				ClassOfDevice:     "0x5A0204",
				Paired:            true,
				Authenticated:     true,
				Connected:         false,
				Trusted:           true,
				RSSI:              &rssi,
				SupportsOPP:       &oppTrue,
				OPPChannel:        9,
				UUIDs:             []string{OPPServiceUUID},
				IsLikelyDumbPhone: true,
				DumbPhoneReason:   "name matches nokia · Phone CoD (0x5A0204) · OPP 0x1105 confirmed",
			},
		},
		simRemoteMaxPkt:  4096,
		simAcceptDelayMs: 40,
	}
}

func (m *MockBackend) Name() string { return "mock" }

func (m *MockBackend) GetAdapterInfo(ctx context.Context) (AdapterInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.adapter, nil
}

func (m *MockBackend) SetPresentedName(ctx context.Context, name string) (AdapterInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adapter.PresentedName = name
	return m.adapter, nil
}

func (m *MockBackend) SetRadioMode(ctx context.Context, connectable, discoverable bool) (AdapterInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adapter.Connectable = connectable
	m.adapter.Discoverable = discoverable
	if connectable || discoverable {
		m.adapter.PowerState = "on"
	}
	return m.adapter, nil
}

func (m *MockBackend) RecoverRadio(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adapter.PowerState = "on"
	m.adapter.Connectable = true
	return "Mock radio reset to Connectable (on).", nil
}

func (m *MockBackend) DiscoverClassic(ctx context.Context, durationSec int) ([]DeviceInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]DeviceInfo, 0, len(m.devices))
	for _, d := range m.devices {
		cp := *d
		cp.LastSeen = time.Now().UTC().Format(time.RFC3339)
		out = append(out, cp)
	}
	return out, nil
}

func (m *MockBackend) ListPaired(ctx context.Context) ([]DeviceInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]DeviceInfo, 0, len(m.devices))
	for _, d := range m.devices {
		if d.Paired {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (m *MockBackend) Pair(ctx context.Context, opts PairOptions) (PairResult, error) {
	mac, err := NormalizeMAC(opts.Address)
	if err != nil {
		return PairResult{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devices[mac]
	if !ok {
		oppTrue := true
		d = &DeviceInfo{
			Address:     mac,
			Name:        "Nokia Phone " + mac[12:],
			SupportsOPP: &oppTrue,
			OPPChannel:  9,
			UUIDs:       []string{OPPServiceUUID},
		}
		m.devices[mac] = d
	}
	d.Paired = true
	d.Authenticated = true
	d.Trusted = opts.Trust
	method := "SSP"
	if opts.PIN != "" && opts.PIN != "0000" {
		method = "PIN"
	}
	return PairResult{
		Success:       true,
		Address:       mac,
		DeviceName:    d.Name,
		Method:        method,
		PresentedName: m.adapter.PresentedName,
		Message:       fmt.Sprintf("Mock paired with %s presenting name %q (%s)", mac, m.adapter.PresentedName, method),
		DurationMs:    120,
	}, nil
}

func (m *MockBackend) Unpair(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.devices[norm]; ok {
		d.Paired = false
		d.Authenticated = false
	}
	return nil
}

func (m *MockBackend) ProbeOPPChannel(ctx context.Context, mac string) (int, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.devices[norm]; ok && d.OPPChannel > 0 {
		return d.OPPChannel, nil
	}
	return 9, nil
}

func (m *MockBackend) InspectLinkKey(ctx context.Context, mac string) (LinkKeyInfo, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return LinkKeyInfo{}, err
	}
	return LinkKeyInfo{
		Address:   norm,
		Available: true,
		Source:    "mock://link-keys/" + norm,
		KeyHex:    "0123456789ABCDEF0123456789ABCDEF",
		Note:      "Simulated 16-byte Bluetooth Classic link key.",
	}, nil
}

func (m *MockBackend) DialOPP(ctx context.Context, mac string, channel int) (io.ReadWriteCloser, error) {
	if _, err := NormalizeMAC(mac); err != nil {
		return nil, err
	}
	clientConn, serverConn := net.Pipe()
	maxPkt := m.simRemoteMaxPkt
	delayMs := m.simAcceptDelayMs
	go func() {
		defer serverConn.Close()
		for {
			pkt, err := obex.ReadPacket(serverConn)
			if err != nil {
				return
			}
			switch pkt[0] {
			case obex.OpConnect:
				_, _ = serverConn.Write(obex.BuildConnectResponse(obex.StatusOK, obex.DefaultVersion, obex.DefaultFlags, maxPkt))
			case obex.OpPut:
				if delayMs > 0 {
					time.Sleep(time.Duration(delayMs) * time.Millisecond)
				}
				_, _ = serverConn.Write(obex.BuildSimpleResponse(obex.StatusContinue))
			case obex.OpPutFinal:
				if delayMs > 0 {
					time.Sleep(time.Duration(delayMs) * time.Millisecond)
				}
				_, _ = serverConn.Write(obex.BuildSimpleResponse(obex.StatusOK))
			case obex.OpDisconnect:
				_, _ = serverConn.Write(obex.BuildSimpleResponse(obex.StatusOK))
				return
			default:
				_, _ = serverConn.Write(obex.BuildSimpleResponse(obex.StatusNotImplemented))
			}
		}
	}()
	return clientConn, nil
}

func (m *MockBackend) StartOPPListener(ctx context.Context, onConn func(InboundConn)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, cancel := context.WithCancel(ctx)
	m.listenerCancel = cancel
	return nil
}

func (m *MockBackend) StopOPPListener() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listenerCancel != nil {
		m.listenerCancel()
		m.listenerCancel = nil
	}
	return nil
}
