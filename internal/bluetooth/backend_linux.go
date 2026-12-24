//go:build linux

package bluetooth

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	bluezService      = "org.bluez"
	bluezAdapterIface = "org.bluez.Adapter1"
	bluezDeviceIface  = "org.bluez.Device1"
	bluezAgentMgr     = "org.bluez.AgentManager1"
	bluezAgentIface   = "org.bluez.Agent1"
	dbusObjMgrIface   = "org.freedesktop.DBus.ObjectManager"
	dbusPropsIface    = "org.freedesktop.DBus.Properties"
)

// NewNativeBackend creates the Ubuntu/Linux BlueZ Classic Bluetooth backend.
func NewNativeBackend() Backend {
	return &linuxBackend{}
}

type linuxBackend struct {
	mu           sync.Mutex
	listenFD     int
	listenCancel context.CancelFunc
}

func (b *linuxBackend) Name() string {
	return "linux-bluez"
}

func (b *linuxBackend) systemBus() (*dbus.Conn, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to BlueZ system D-Bus: %w (is bluetoothd running?)", err)
	}
	return conn, nil
}

func (b *linuxBackend) findAdapter(conn *dbus.Conn) (dbus.ObjectPath, map[string]dbus.Variant, error) {
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	obj := conn.Object(bluezService, dbus.ObjectPath("/"))
	if err := obj.Call(dbusObjMgrIface+".GetManagedObjects", 0).Store(&objs); err != nil {
		return "", nil, fmt.Errorf("BlueZ GetManagedObjects failed: %w", err)
	}
	for path, ifaces := range objs {
		if props, ok := ifaces[bluezAdapterIface]; ok {
			return path, props, nil
		}
	}
	return "", nil, fmt.Errorf("no Bluetooth adapter found in BlueZ")
}

func (b *linuxBackend) GetAdapterInfo(ctx context.Context) (AdapterInfo, error) {
	info := AdapterInfo{
		OS:            "linux",
		BackendName:   "Ubuntu BlueZ D-Bus + Linux AF_BLUETOOTH RFCOMM",
		CanRenameLive: true,
		WakeSupported: true,
		RenameNote:    "Ubuntu/BlueZ supports changing the presented computer name live via Adapter1.Alias (no reboot required).",
		PowerState:    "not_found",
	}
	conn, err := b.systemBus()
	if err != nil {
		return info, err
	}
	_, props, err := b.findAdapter(conn)
	if err != nil {
		return info, err
	}
	info.Available = true
	info.HardwarePresent = true
	info.Address = variantStr(props["Address"])
	info.SystemName = variantStr(props["Name"])
	info.HardwareName = info.SystemName
	info.PresentedName = variantStr(props["Alias"])
	if info.PresentedName == "" {
		info.PresentedName = info.SystemName
	}
	powered := variantBool(props["Powered"])
	if powered {
		info.PowerState = "on"
	} else {
		info.PowerState = "off"
	}
	info.Connectable = powered
	info.Discoverable = variantBool(props["Discoverable"])
	info.DiscoverableTimeoutS = variantUint32(props["DiscoverableTimeout"])
	return info, nil
}

func (b *linuxBackend) SetPresentedName(ctx context.Context, name string) (AdapterInfo, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return AdapterInfo{}, fmt.Errorf("presented name cannot be empty")
	}
	conn, err := b.systemBus()
	if err != nil {
		return AdapterInfo{}, err
	}
	path, _, err := b.findAdapter(conn)
	if err != nil {
		return AdapterInfo{}, err
	}
	obj := conn.Object(bluezService, path)
	if err := obj.Call(dbusPropsIface+".Set", 0, bluezAdapterIface, "Alias", dbus.MakeVariant(name)).Err; err != nil {
		return AdapterInfo{}, fmt.Errorf("set BlueZ Adapter1.Alias: %w", err)
	}
	return b.GetAdapterInfo(ctx)
}

func (b *linuxBackend) SetRadioMode(ctx context.Context, connectable, discoverable bool) (AdapterInfo, error) {
	conn, err := b.systemBus()
	if err != nil {
		return AdapterInfo{}, err
	}
	path, _, err := b.findAdapter(conn)
	if err != nil {
		return AdapterInfo{}, err
	}
	obj := conn.Object(bluezService, path)
	powered := connectable || discoverable
	if err := obj.Call(dbusPropsIface+".Set", 0, bluezAdapterIface, "Powered", dbus.MakeVariant(powered)).Err; err != nil {
		return AdapterInfo{}, fmt.Errorf("set Powered=%v: %w", powered, err)
	}
	if powered {
		_ = obj.Call(dbusPropsIface+".Set", 0, bluezAdapterIface, "Pairable", dbus.MakeVariant(true)).Err
		_ = obj.Call(dbusPropsIface+".Set", 0, bluezAdapterIface, "Discoverable", dbus.MakeVariant(discoverable)).Err
	}
	return b.GetAdapterInfo(ctx)
}

func (b *linuxBackend) RecoverRadio(ctx context.Context) (string, error) {
	_ = exec.CommandContext(ctx, "rfkill", "unblock", "bluetooth").Run()
	info, err := b.SetRadioMode(ctx, true, false)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("BlueZ adapter %s (%s) powered on in Connectable mode.", info.Address, info.PresentedName), nil
}

func (b *linuxBackend) DiscoverClassic(ctx context.Context, durationSec int) ([]DeviceInfo, error) {
	if durationSec <= 0 {
		durationSec = 8
	}
	if durationSec > 30 {
		durationSec = 30
	}
	conn, err := b.systemBus()
	if err != nil {
		return nil, err
	}
	adapterPath, _, err := b.findAdapter(conn)
	if err != nil {
		return nil, err
	}
	adapterObj := conn.Object(bluezService, adapterPath)

	// Restrict discovery strictly to Bluetooth Classic (BR/EDR) — no BLE devices.
	filter := map[string]dbus.Variant{
		"Transport": dbus.MakeVariant("bredr"),
	}
	_ = adapterObj.Call(bluezAdapterIface+".SetDiscoveryFilter", 0, filter).Err
	if err := adapterObj.Call(bluezAdapterIface+".StartDiscovery", 0).Err; err != nil {
		// Ignore "InProgress" if already scanning.
		if !strings.Contains(err.Error(), "InProgress") {
			return nil, fmt.Errorf("StartDiscovery failed: %w", err)
		}
	}
	defer func() {
		_ = adapterObj.Call(bluezAdapterIface+".StopDiscovery", 0).Err
	}()

	select {
	case <-ctx.Done():
	case <-time.After(time.Duration(durationSec) * time.Second):
	}

	return b.listDevices(conn, false)
}

func (b *linuxBackend) ListPaired(ctx context.Context) ([]DeviceInfo, error) {
	conn, err := b.systemBus()
	if err != nil {
		return nil, err
	}
	return b.listDevices(conn, true)
}

func (b *linuxBackend) listDevices(conn *dbus.Conn, pairedOnly bool) ([]DeviceInfo, error) {
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	obj := conn.Object(bluezService, dbus.ObjectPath("/"))
	if err := obj.Call(dbusObjMgrIface+".GetManagedObjects", 0).Store(&objs); err != nil {
		return nil, err
	}
	out := make([]DeviceInfo, 0)
	for _, ifaces := range objs {
		props, ok := ifaces[bluezDeviceIface]
		if !ok {
			continue
		}
		paired := variantBool(props["Paired"])
		if pairedOnly && !paired {
			continue
		}
		addr := variantStr(props["Address"])
		if addr == "" {
			continue
		}
		name := variantStr(props["Alias"])
		if name == "" {
			name = variantStr(props["Name"])
		}
		uuids := variantStrSlice(props["UUIDs"])
		var supportsOPP *bool
		if len(uuids) > 0 {
			has := false
			for _, u := range uuids {
				if strings.EqualFold(u, OPPServiceUUID) || strings.HasPrefix(strings.ToLower(u), "00001105-") {
					has = true
					break
				}
			}
			supportsOPP = &has
		}
		var rssiPtr *int16
		if v, ok := props["RSSI"]; ok {
			if r, ok := v.Value().(int16); ok {
				rssiPtr = &r
			}
		}
		cls := variantUint32(props["Class"])
		clsStr := ""
		if cls != 0 {
			clsStr = fmt.Sprintf("0x%06X", cls)
		}
		di := DeviceInfo{
			Address:       strings.ToUpper(addr),
			Name:          name,
			ClassOfDevice: clsStr,
			Paired:        paired,
			Authenticated: paired,
			Connected:     variantBool(props["Connected"]),
			Trusted:       variantBool(props["Trusted"]),
			RSSI:          rssiPtr,
			SupportsOPP:   supportsOPP,
			UUIDs:         uuids,
		}
		ClassifyDumbPhone(&di)
		out = append(out, di)
	}
	return out, nil
}

// bluezPairAgent implements org.bluez.Agent1 for headless PIN/SSP pairing without OS popups.
type bluezPairAgent struct {
	pin        string
	autoAccept bool
	mu         sync.Mutex
	method     string
	passkey    string
}

func (a *bluezPairAgent) Release() *dbus.Error { return nil }
func (a *bluezPairAgent) Cancel() *dbus.Error  { return nil }

func (a *bluezPairAgent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) {
	a.mu.Lock()
	a.method = "PIN"
	a.mu.Unlock()
	if a.pin == "" {
		return "0000", nil
	}
	return a.pin, nil
}

func (a *bluezPairAgent) DisplayPinCode(device dbus.ObjectPath, pincode string) *dbus.Error {
	a.mu.Lock()
	a.method = "PIN"
	a.passkey = pincode
	a.mu.Unlock()
	return nil
}

func (a *bluezPairAgent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) {
	a.mu.Lock()
	a.method = "SSP"
	a.mu.Unlock()
	v, _ := strconv.Atoi(a.pin)
	return uint32(v), nil
}

func (a *bluezPairAgent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	a.mu.Lock()
	a.method = "SSP"
	a.passkey = fmt.Sprintf("%06d", passkey)
	a.mu.Unlock()
	return nil
}

func (a *bluezPairAgent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	a.mu.Lock()
	a.method = "SSP"
	a.passkey = fmt.Sprintf("%06d", passkey)
	a.mu.Unlock()
	if !a.autoAccept {
		return dbus.NewError("org.bluez.Error.Rejected", []interface{}{"auto_accept disabled"})
	}
	return nil
}

func (a *bluezPairAgent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error {
	return nil
}

func (a *bluezPairAgent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error {
	return nil
}

func (b *linuxBackend) Pair(ctx context.Context, opts PairOptions) (PairResult, error) {
	start := time.Now()
	mac, err := NormalizeMAC(opts.Address)
	if err != nil {
		return PairResult{}, err
	}
	if opts.PIN == "" {
		opts.PIN = "0000"
	}
	conn, err := b.systemBus()
	if err != nil {
		return PairResult{}, err
	}
	adapterPath, props, err := b.findAdapter(conn)
	if err != nil {
		return PairResult{}, err
	}
	presentedName := variantStr(props["Alias"])
	if presentedName == "" {
		presentedName = variantStr(props["Name"])
	}

	devPath := dbus.ObjectPath(string(adapterPath) + "/dev_" + strings.ReplaceAll(mac, ":", "_"))
	agentPath := dbus.ObjectPath(fmt.Sprintf("/org/btstudio/agent_%d", time.Now().UnixNano()))
	agent := &bluezPairAgent{pin: opts.PIN, autoAccept: opts.AutoAccept}

	if err := conn.Export(agent, agentPath, bluezAgentIface); err != nil {
		return PairResult{}, fmt.Errorf("export BlueZ pairing agent: %w", err)
	}
	defer conn.Export(nil, agentPath, bluezAgentIface)

	capability := "NoInputNoOutput"
	if opts.RequireMITM {
		capability = "KeyboardDisplay"
	} else if opts.AutoAccept {
		capability = "DisplayYesNo"
	}

	mgr := conn.Object(bluezService, dbus.ObjectPath("/org/bluez"))
	if err := mgr.Call(bluezAgentMgr+".RegisterAgent", 0, agentPath, capability).Err; err != nil {
		return PairResult{}, fmt.Errorf("RegisterAgent failed: %w", err)
	}
	defer mgr.Call(bluezAgentMgr+".UnregisterAgent", 0, agentPath)
	_ = mgr.Call(bluezAgentMgr+".RequestDefaultAgent", 0, agentPath).Err

	devObj := conn.Object(bluezService, devPath)
	call := devObj.CallWithContext(ctx, bluezDeviceIface+".Pair", 0)
	if call.Err != nil {
		if strings.Contains(call.Err.Error(), "AlreadyExists") {
			return PairResult{
				Success:       true,
				Address:       mac,
				Method:        "AlreadyPaired",
				PresentedName: presentedName,
				Message:       "Device is already paired in BlueZ.",
				DurationMs:    time.Since(start).Milliseconds(),
			}, nil
		}
		return PairResult{
			Success:       false,
			Address:       mac,
			Method:        agent.method,
			PresentedName: presentedName,
			PasskeyShown:  agent.passkey,
			Message:       fmt.Sprintf("BlueZ Pair() failed: %v", call.Err),
			DurationMs:    time.Since(start).Milliseconds(),
		}, call.Err
	}

	if opts.Trust {
		_ = devObj.Call(dbusPropsIface+".Set", 0, bluezDeviceIface, "Trusted", dbus.MakeVariant(true)).Err
	}

	method := agent.method
	if method == "" {
		method = "SSP"
	}
	return PairResult{
		Success:       true,
		Address:       mac,
		Method:        method,
		PresentedName: presentedName,
		PasskeyShown:  agent.passkey,
		Message:       fmt.Sprintf("Paired %s via BlueZ (%s) presenting name %q", mac, method, presentedName),
		DurationMs:    time.Since(start).Milliseconds(),
	}, nil
}

func (b *linuxBackend) Unpair(ctx context.Context, mac string) error {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return err
	}
	conn, err := b.systemBus()
	if err != nil {
		return err
	}
	adapterPath, _, err := b.findAdapter(conn)
	if err != nil {
		return err
	}
	devPath := dbus.ObjectPath(string(adapterPath) + "/dev_" + strings.ReplaceAll(norm, ":", "_"))
	return conn.Object(bluezService, adapterPath).CallWithContext(ctx, bluezAdapterIface+".RemoveDevice", 0, devPath).Err
}

var sdpChannelRe = regexp.MustCompile(`(?i)Channel:\s*(\d+)`)

func (b *linuxBackend) ProbeOPPChannel(ctx context.Context, mac string) (int, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return 0, err
	}
	// Use sdptool (standard bluez package on Ubuntu) to query SDP for OPUSH (0x1105).
	cmd := exec.CommandContext(ctx, "sdptool", "search", "--bdaddr", norm, "OPUSH")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("sdptool search OPUSH failed (%v): %s (install bluez if missing, or specify rfcomm_channel manually)", err, strings.TrimSpace(string(out)))
	}
	m := sdpChannelRe.FindStringSubmatch(string(out))
	if len(m) < 2 {
		return 0, fmt.Errorf("OBEX Object Push (0x1105) channel not found in SDP output for %s", norm)
	}
	ch, err := strconv.Atoi(m[1])
	if err != nil || ch < 1 || ch > 30 {
		return 0, fmt.Errorf("invalid RFCOMM channel %q in SDP output", m[1])
	}
	return ch, nil
}

func (b *linuxBackend) InspectLinkKey(ctx context.Context, mac string) (LinkKeyInfo, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return LinkKeyInfo{}, err
	}
	adapter, _ := b.GetAdapterInfo(ctx)
	infoPath := filepath.Join("/var/lib/bluetooth", adapter.Address, norm, "info")
	data, err := os.ReadFile(infoPath)
	if err != nil {
		return LinkKeyInfo{
			Address:   norm,
			Available: false,
			Source:    infoPath,
			Note:      fmt.Sprintf("Could not read BlueZ link key file (%v). BlueZ stores keys root-only under /var/lib/bluetooth.", err),
		}, nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Key=") {
			return LinkKeyInfo{
				Address:   norm,
				Available: true,
				Source:    infoPath,
				KeyHex:    strings.TrimPrefix(line, "Key="),
				Note:      "16-byte BlueZ Classic LinkKey read from device info file.",
			}, nil
		}
	}
	return LinkKeyInfo{
		Address:   norm,
		Available: false,
		Source:    infoPath,
		Note:      "Device info exists but no [LinkKey] entry was found.",
	}, nil
}

func (b *linuxBackend) DialOPP(ctx context.Context, mac string, channel int) (io.ReadWriteCloser, error) {
	macBytes, err := ParseMACBytes(mac)
	if err != nil {
		return nil, err
	}
	if channel <= 0 {
		ch, err := b.ProbeOPPChannel(ctx, mac)
		if err != nil {
			return nil, err
		}
		channel = ch
	}

	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_STREAM, unix.BTPROTO_RFCOMM)
	if err != nil {
		return nil, fmt.Errorf("AF_BLUETOOTH RFCOMM socket failed: %w", err)
	}

	// Linux SockaddrRFCOMM expects BD_ADDR in little-endian (reversed) byte order.
	var leAddr [6]byte
	for i := 0; i < 6; i++ {
		leAddr[i] = macBytes[5-i]
	}
	sa := &unix.SockaddrRFCOMM{
		Addr:    leAddr,
		Channel: uint8(channel),
	}

	type connRes struct{ err error }
	chDone := make(chan connRes, 1)
	go func() {
		chDone <- connRes{err: unix.Connect(fd, sa)}
	}()

	select {
	case <-ctx.Done():
		_ = unix.Close(fd)
		return nil, ctx.Err()
	case res := <-chDone:
		if res.err != nil {
			_ = unix.Close(fd)
			return nil, fmt.Errorf("RFCOMM connect to %s ch %d failed: %w", mac, channel, res.err)
		}
	}

	return os.NewFile(uintptr(fd), fmt.Sprintf("rfcomm-%s-%d", mac, channel)), nil
}

func (b *linuxBackend) StartOPPListener(ctx context.Context, onConn func(InboundConn)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listenFD > 0 {
		return nil
	}

	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_STREAM, unix.BTPROTO_RFCOMM)
	if err != nil {
		return fmt.Errorf("RFCOMM listen socket failed: %w", err)
	}
	channel := uint8(9)
	sa := &unix.SockaddrRFCOMM{Channel: channel}
	if err := unix.Bind(fd, sa); err != nil {
		_ = unix.Close(fd)
		return fmt.Errorf("RFCOMM bind channel %d failed: %w", channel, err)
	}
	if err := unix.Listen(fd, 4); err != nil {
		_ = unix.Close(fd)
		return fmt.Errorf("RFCOMM listen failed: %w", err)
	}

	// Best-effort SDP registration (requires bluetoothd -C / compat mode for sdptool add).
	_ = exec.Command("sdptool", "add", fmt.Sprintf("--channel=%d", channel), "OPUSH").Run()

	lCtx, cancel := context.WithCancel(ctx)
	b.listenFD = fd
	b.listenCancel = cancel

	go func() {
		defer func() {
			b.mu.Lock()
			if b.listenFD == fd {
				_ = unix.Close(fd)
				b.listenFD = 0
			}
			b.mu.Unlock()
		}()
		for {
			select {
			case <-lCtx.Done():
				return
			default:
			}
			nfd, rsa, err := unix.Accept(fd)
			if err != nil {
				if lCtx.Err() != nil {
					return
				}
				continue
			}
			remoteMAC := "00:00:00:00:00:00"
			if rf, ok := rsa.(*unix.SockaddrRFCOMM); ok {
				remoteMAC = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
					rf.Addr[5], rf.Addr[4], rf.Addr[3], rf.Addr[2], rf.Addr[1], rf.Addr[0])
			}
			f := os.NewFile(uintptr(nfd), "rfcomm-in-"+remoteMAC)
			go onConn(InboundConn{RemoteMAC: remoteMAC, Stream: f})
		}
	}()
	return nil
}

func (b *linuxBackend) StopOPPListener() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listenCancel != nil {
		b.listenCancel()
		b.listenCancel = nil
	}
	if b.listenFD > 0 {
		_ = unix.Close(b.listenFD)
		b.listenFD = 0
	}
	return nil
}

// Compile-time guard that *os.File satisfies net.Conn-like io.ReadWriteCloser.
var _ io.ReadWriteCloser = (*os.File)(nil)
var _ net.Error = (net.Error)(nil)

func variantStr(v dbus.Variant) string {
	s, _ := v.Value().(string)
	return s
}

func variantBool(v dbus.Variant) bool {
	b, _ := v.Value().(bool)
	return b
}

func variantUint32(v dbus.Variant) uint32 {
	u, _ := v.Value().(uint32)
	return u
}

func variantStrSlice(v dbus.Variant) []string {
	s, _ := v.Value().([]string)
	return s
}
