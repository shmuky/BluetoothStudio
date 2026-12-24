//go:build windows

package bluetooth

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	afBth          = 32
	sockStream     = 1
	bthProtoRFCOMM = 3
	btPortAny      = 0xFFFFFFFF

	bluetoothMaxNameSize = 248

	// Win32 AUTHENTICATION_REQUIREMENTS
	mitmProtectionNotRequired = 0x00
	mitmProtectionRequired    = 0x01

	// Win32 BLUETOOTH_AUTHENTICATION_METHOD
	btAuthMethodLegacy            = 0x1
	btAuthMethodOOB               = 0x2
	btAuthMethodNumericComparison = 0x3
	btAuthMethodPasskeyNotif      = 0x4
	btAuthMethodPasskey           = 0x5
)

var (
	// Standard OBEX Object Push Profile GUID: {00001105-0000-1000-8000-00805F9B34FB}
	oppServiceGUID = windows.GUID{
		Data1: 0x00001105,
		Data2: 0x0000,
		Data3: 0x1000,
		Data4: [8]byte{0x80, 0x00, 0x00, 0x80, 0x5F, 0x9B, 0x34, 0xFB},
	}

	modBthProps = syscall.NewLazyDLL("bthprops.cpl")
	modWs2_32   = syscall.NewLazyDLL("ws2_32.dll")

	procBluetoothFindFirstRadio             = modBthProps.NewProc("BluetoothFindFirstRadio")
	procBluetoothFindRadioClose             = modBthProps.NewProc("BluetoothFindRadioClose")
	procBluetoothGetRadioInfo               = modBthProps.NewProc("BluetoothGetRadioInfo")
	procBluetoothIsConnectable              = modBthProps.NewProc("BluetoothIsConnectable")
	procBluetoothIsDiscoverable             = modBthProps.NewProc("BluetoothIsDiscoverable")
	procBluetoothEnableIncomingConnections  = modBthProps.NewProc("BluetoothEnableIncomingConnections")
	procBluetoothEnableDiscovery            = modBthProps.NewProc("BluetoothEnableDiscovery")
	procBluetoothFindFirstDevice            = modBthProps.NewProc("BluetoothFindFirstDevice")
	procBluetoothFindNextDevice             = modBthProps.NewProc("BluetoothFindNextDevice")
	procBluetoothFindDeviceClose            = modBthProps.NewProc("BluetoothFindDeviceClose")
	procBluetoothRegisterForAuthEx          = modBthProps.NewProc("BluetoothRegisterForAuthenticationEx")
	procBluetoothUnregisterAuth             = modBthProps.NewProc("BluetoothUnregisterAuthentication")
	procBluetoothAuthenticateDeviceEx       = modBthProps.NewProc("BluetoothAuthenticateDeviceEx")
	procBluetoothSendAuthResponseEx         = modBthProps.NewProc("BluetoothSendAuthenticationResponseEx")
	procBluetoothRemoveDevice               = modBthProps.NewProc("BluetoothRemoveDevice")
	procBluetoothEnumerateInstalledServices = modBthProps.NewProc("BluetoothEnumerateInstalledServices")

	procWSAStartup  = modWs2_32.NewProc("WSAStartup")
	procSocket      = modWs2_32.NewProc("socket")
	procConnect     = modWs2_32.NewProc("connect")
	procBind        = modWs2_32.NewProc("bind")
	procListen      = modWs2_32.NewProc("listen")
	procAccept      = modWs2_32.NewProc("accept")
	procSend        = modWs2_32.NewProc("send")
	procRecv        = modWs2_32.NewProc("recv")
	procClosesocket = modWs2_32.NewProc("closesocket")
	procSetsockopt  = modWs2_32.NewProc("setsockopt")
)

type btFindRadioParams struct {
	dwSize uint32
}

type btRadioInfo struct {
	dwSize        uint32
	address       uint64
	szName        [bluetoothMaxNameSize]uint16
	ulClassOfDev  uint32
	lmpSubversion uint16
	manufacturer  uint16
}

type systemTime struct {
	wYear, wMonth, wDayOfWeek, wDay, wHour, wMinute, wSecond, wMilliseconds uint16
}

type btDeviceInfo struct {
	dwSize          uint32
	address         uint64
	ulClassOfDevice uint32
	fConnected      int32
	fRemembered     int32
	fAuthenticated  int32
	stLastSeen      systemTime
	stLastUsed      systemTime
	szName          [bluetoothMaxNameSize]uint16
}

type btDeviceSearchParams struct {
	dwSize               uint32
	fReturnAuthenticated int32
	fReturnRemembered    int32
	fReturnUnknown       int32
	fReturnConnected     int32
	fIssueInquiry        int32
	cTimeoutMultiplier   uint8
	_                    [3]byte
	hRadio               syscall.Handle
}

type btAuthCallbackParams struct {
	deviceInfo           btDeviceInfo
	authenticationMethod uint32
	ioCapability         uint32
	authenticationReqs   uint32
	numericValue         uint32 // union: Numeric_Value / Passkey
}

type btAuthResponse struct {
	bthAddressRemote uint64
	authMethod       uint32
	payload          [24]byte // union: PIN (16B+len), OOB, NumericComp (4B), Passkey (4B)
	negativeResponse uint8
	_                [3]byte
}

// NewNativeBackend creates the Windows Win32 Bluetooth Classic backend.
func NewNativeBackend() Backend {
	ensureWSA()
	return &windowsBackend{}
}

var wsaOnce sync.Once

func ensureWSA() {
	wsaOnce.Do(func() {
		var wsaData [512]byte
		_, _, _ = procWSAStartup.Call(0x0202, uintptr(unsafe.Pointer(&wsaData[0])))
	})
}

type windowsBackend struct {
	mu           sync.Mutex
	listenSock   uintptr
	listenCancel context.CancelFunc
}

func (b *windowsBackend) Name() string {
	return "windows-win32"
}

func (b *windowsBackend) openFirstRadio() (syscall.Handle, error) {
	params := btFindRadioParams{dwSize: uint32(unsafe.Sizeof(btFindRadioParams{}))}
	var hRadio syscall.Handle
	hFind, _, err := procBluetoothFindFirstRadio.Call(
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(&hRadio)),
	)
	if hFind == 0 {
		return 0, fmt.Errorf("no Windows Bluetooth radio found (%v)", err)
	}
	_, _, _ = procBluetoothFindRadioClose.Call(hFind)
	return hRadio, nil
}

func (b *windowsBackend) GetAdapterInfo(ctx context.Context) (AdapterInfo, error) {
	info := AdapterInfo{
		OS:            "windows",
		BackendName:   "Windows Win32 bthprops.cpl + Winsock2 AF_BTH RFCOMM",
		CanRenameLive: false,
		WakeSupported: true,
		RenameNote:    "Windows Bluetooth Classic has no per-peer friendly name API — it always presents the Windows computer name. Change via: Rename-Computer -NewName \"<name>\" -Restart (or use Ubuntu/BlueZ for live per-experiment adapter renaming).",
		PowerState:    "not_found",
	}
	hRadio, err := b.openFirstRadio()
	if err != nil {
		// Even when Bluetooth is switched OFF in Windows Settings, detect the physical radio via PnP!
		if hwName := probeWindowsBluetoothHardware(ctx); hwName != "" {
			info.HardwarePresent = true
			info.HardwareName = hwName
			info.PowerState = "off"
			return info, nil
		}
		return info, err
	}
	defer syscall.CloseHandle(hRadio)

	var ri btRadioInfo
	ri.dwSize = uint32(unsafe.Sizeof(ri))
	ret, _, _ := procBluetoothGetRadioInfo.Call(uintptr(hRadio), uintptr(unsafe.Pointer(&ri)))
	if ret != 0 {
		return info, fmt.Errorf("BluetoothGetRadioInfo failed with Win32 code %d", ret)
	}

	connRet, _, _ := procBluetoothIsConnectable.Call(uintptr(hRadio))
	discRet, _, _ := procBluetoothIsDiscoverable.Call(uintptr(hRadio))

	name := windows.UTF16ToString(ri.szName[:])
	info.Available = true
	info.HardwarePresent = true
	info.Address = formatWinBTAddr(ri.address)
	info.PresentedName = name
	info.SystemName = name
	info.Connectable = connRet != 0
	info.Discoverable = discRet != 0
	if info.Connectable || info.Discoverable {
		info.PowerState = "on"
	} else {
		info.PowerState = "off"
	}
	info.Manufacturer = fmt.Sprintf("0x%04X", ri.manufacturer)
	return info, nil
}

func probeWindowsBluetoothHardware(ctx context.Context) string {
	pCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ps := `$ProgressPreference='SilentlyContinue'; $d = Get-PnpDevice -Class Bluetooth -ErrorAction SilentlyContinue | Where-Object { $_.InstanceId -notmatch '^(BTHENUM|BTHLEDEVICE|BTHLE|BTH\\|SWD\\BTH)' } | Select-Object -First 1; if ($d) { Write-Output $d.FriendlyName }`
	out, err := exec.CommandContext(pCtx, "powershell", "-NoProfile", "-Command", ps).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (b *windowsBackend) SetPresentedName(ctx context.Context, name string) (AdapterInfo, error) {
	info, _ := b.GetAdapterInfo(ctx)
	return info, fmt.Errorf(
		"Windows does not allow changing the Bluetooth Classic presented name live via API (current: %q). "+
			"On Windows, the presented name follows the PC hostname — run elevated PowerShell: Rename-Computer -NewName %q -Restart. "+
			"For live per-test presented name experiments, use the Ubuntu/BlueZ version of Bluetooth Studio.",
		info.PresentedName, name,
	)
}

func (b *windowsBackend) SetRadioMode(ctx context.Context, connectable, discoverable bool) (AdapterInfo, error) {
	hRadio, err := b.openFirstRadio()
	if err != nil {
		return AdapterInfo{}, err
	}
	defer syscall.CloseHandle(hRadio)

	cVal := uintptr(0)
	if connectable || discoverable {
		cVal = 1
	}
	dVal := uintptr(0)
	if discoverable {
		dVal = 1
	}
	_, _, _ = procBluetoothEnableIncomingConnections.Call(uintptr(hRadio), cVal)
	_, _, _ = procBluetoothEnableDiscovery.Call(uintptr(hRadio), dVal)
	return b.GetAdapterInfo(ctx)
}

func (b *windowsBackend) RecoverRadio(ctx context.Context) (string, error) {
	// Tier 1: Soft-enable if Win32 already has a radio handle
	if info, err := b.SetRadioMode(ctx, true, false); err == nil && info.PowerState == "on" {
		return fmt.Sprintf("Windows Bluetooth radio %s (%s) is ON (Connectable).", info.Address, info.PresentedName), nil
	}

	// Tier 2: Non-elevated WinRT Windows.Devices.Radios.Radio API (toggles Windows Quick Settings BT switch ON)
	winrtPS := `
$ProgressPreference = 'SilentlyContinue'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `' })[0]
function Await($WinRtTask, $ResultType) {
  $asTask = $asTaskGeneric.MakeGenericMethod($ResultType)
  $netTask = $asTask.Invoke($null, @($WinRtTask))
  $netTask.Wait(-1) | Out-Null
  $netTask.Result
}
[Windows.Devices.Radios.Radio,Windows.System.Devices,ContentType=WindowsRuntime] | Out-Null
[Windows.Devices.Radios.RadioState,Windows.System.Devices,ContentType=WindowsRuntime] | Out-Null
$radios = Await ([Windows.Devices.Radios.Radio]::GetRadiosAsync()) ([System.Collections.Generic.IReadOnlyList[Windows.Devices.Radios.Radio]])
$bt = $radios | Where-Object { $_.Kind -eq 'Bluetooth' } | Select-Object -First 1
if ($bt) {
  $res = Await ($bt.SetStateAsync([Windows.Devices.Radios.RadioState]::On)) ([Windows.Devices.Radios.RadioAccessStatus])
  Write-Output ("WinRT:" + $res)
}
`
	wCtx, wCancel := context.WithTimeout(ctx, 10*time.Second)
	defer wCancel()
	if out, err := exec.CommandContext(wCtx, "powershell", "-NoProfile", "-Command", winrtPS).CombinedOutput(); err == nil {
		if strings.Contains(string(out), "WinRT:Allowed") {
			time.Sleep(1500 * time.Millisecond)
			if info, err := b.GetAdapterInfo(ctx); err == nil && info.PowerState == "on" {
				return fmt.Sprintf("Woke Windows Bluetooth radio %s (%s) via WinRT Radio API.", info.Address, info.PresentedName), nil
			}
		}
	}

	// Tier 3: Escalate to PnP device disable/enable + disable USB selective suspend (matching btserver WindowsBluetoothRadioProbe.cs)
	ps := `$ProgressPreference='SilentlyContinue'; $d = Get-PnpDevice -Class Bluetooth | Where-Object { $_.InstanceId -notmatch '^(BTHENUM|BTHLEDEVICE|BTHLE|BTH\\|SWD\\BTH)' } | Select-Object -First 1; if (-not $d) { throw 'No physical Bluetooth radio PnP device found' }; Disable-PnpDevice -InstanceId $d.InstanceId -Confirm:$false; Start-Sleep -Seconds 2; Enable-PnpDevice -InstanceId $d.InstanceId -Confirm:$false; Start-Sleep -Seconds 2; Write-Output $d.FriendlyName`
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", ps).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("Windows Bluetooth auto-wake failed (WinRT + PnP): %s — try toggling Bluetooth ON in Windows Settings or running elevated", strings.TrimSpace(string(out)))
	}
	return fmt.Sprintf("Restarted Windows Bluetooth radio via PnP: %s", strings.TrimSpace(string(out))), nil
}

func (b *windowsBackend) DiscoverClassic(ctx context.Context, durationSec int) ([]DeviceInfo, error) {
	return b.enumerateDevices(true, durationSec)
}

func (b *windowsBackend) ListPaired(ctx context.Context) ([]DeviceInfo, error) {
	return b.enumerateDevices(false, 0)
}

func (b *windowsBackend) enumerateDevices(inquiry bool, durationSec int) ([]DeviceInfo, error) {
	hRadio, err := b.openFirstRadio()
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(hRadio)

	mult := uint8(4) // ~5.12s (units of 1.28s)
	if durationSec > 0 {
		m := int(float64(durationSec) / 1.28)
		if m < 1 {
			m = 1
		}
		if m > 48 {
			m = 48
		}
		mult = uint8(m)
	}

	params := btDeviceSearchParams{
		dwSize:               uint32(unsafe.Sizeof(btDeviceSearchParams{})),
		fReturnAuthenticated: 1,
		fReturnRemembered:    1,
		fReturnConnected:     1,
		hRadio:               hRadio,
	}
	if inquiry {
		params.fReturnUnknown = 1
		params.fIssueInquiry = 1
		params.cTimeoutMultiplier = mult
	}

	var dev btDeviceInfo
	dev.dwSize = uint32(unsafe.Sizeof(dev))

	hFind, _, _ := procBluetoothFindFirstDevice.Call(
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(&dev)),
	)
	if hFind == 0 {
		return []DeviceInfo{}, nil
	}
	defer procBluetoothFindDeviceClose.Call(hFind)

	out := make([]DeviceInfo, 0)
	for {
		di := DeviceInfo{
			Address:       formatWinBTAddr(dev.address),
			Name:          windows.UTF16ToString(dev.szName[:]),
			ClassOfDevice: fmt.Sprintf("0x%06X", dev.ulClassOfDevice),
			Paired:        dev.fRemembered != 0 || dev.fAuthenticated != 0,
			Authenticated: dev.fAuthenticated != 0,
			Connected:     dev.fConnected != 0,
			Trusted:       dev.fAuthenticated != 0,
		}
		ClassifyDumbPhone(&di)
		out = append(out, di)
		ret, _, _ := procBluetoothFindNextDevice.Call(hFind, uintptr(unsafe.Pointer(&dev)))
		if ret == 0 {
			break
		}
	}
	return out, nil
}

func (b *windowsBackend) Pair(ctx context.Context, opts PairOptions) (PairResult, error) {
	start := time.Now()
	mac, err := NormalizeMAC(opts.Address)
	if err != nil {
		return PairResult{}, err
	}
	addrU64, err := parseWinBTAddr(mac)
	if err != nil {
		return PairResult{}, err
	}
	if opts.PIN == "" {
		opts.PIN = "0000"
	}

	adapterInfo, _ := b.GetAdapterInfo(ctx)
	hRadio, err := b.openFirstRadio()
	if err != nil {
		return PairResult{}, err
	}
	defer syscall.CloseHandle(hRadio)

	var dev btDeviceInfo
	dev.dwSize = uint32(unsafe.Sizeof(dev))
	dev.address = addrU64

	var observedMethod string
	var observedPasskey string

	cb := syscall.NewCallback(func(pvParam uintptr, pAuthParams *btAuthCallbackParams) uintptr {
		if pAuthParams == nil {
			return 0
		}
		var resp btAuthResponse
		resp.bthAddressRemote = pAuthParams.deviceInfo.address
		resp.authMethod = pAuthParams.authenticationMethod
		if !opts.AutoAccept {
			resp.negativeResponse = 1
		}
		switch pAuthParams.authenticationMethod {
		case btAuthMethodLegacy:
			observedMethod = "PIN"
			pinBytes := []byte(opts.PIN)
			if len(pinBytes) > 16 {
				pinBytes = pinBytes[:16]
			}
			copy(resp.payload[:16], pinBytes)
			resp.payload[16] = byte(len(pinBytes))
		case btAuthMethodNumericComparison:
			observedMethod = "SSP"
			observedPasskey = fmt.Sprintf("%06d", pAuthParams.numericValue)
			binary.LittleEndian.PutUint32(resp.payload[:4], pAuthParams.numericValue)
		case btAuthMethodPasskey, btAuthMethodPasskeyNotif:
			observedMethod = "SSP"
			observedPasskey = fmt.Sprintf("%06d", pAuthParams.numericValue)
			binary.LittleEndian.PutUint32(resp.payload[:4], pAuthParams.numericValue)
		default:
			observedMethod = "SSP"
		}
		_, _, _ = procBluetoothSendAuthResponseEx.Call(uintptr(hRadio), uintptr(unsafe.Pointer(&resp)))
		return 1
	})

	var hReg uintptr
	rReg, _, _ := procBluetoothRegisterForAuthEx.Call(
		uintptr(unsafe.Pointer(&dev)),
		uintptr(unsafe.Pointer(&hReg)),
		cb,
		0,
	)
	if rReg == 0 && hReg != 0 {
		defer procBluetoothUnregisterAuth.Call(hReg)
	}

	authReqs := uintptr(mitmProtectionNotRequired)
	if opts.RequireMITM {
		authReqs = uintptr(mitmProtectionRequired)
	}

	ret, _, _ := procBluetoothAuthenticateDeviceEx.Call(
		0, // hwndParent = NULL (headless)
		uintptr(hRadio),
		uintptr(unsafe.Pointer(&dev)),
		0, // pbtOobData = NULL
		authReqs,
	)

	if observedMethod == "" {
		observedMethod = "SSP"
	}
	if ret == 0 || ret == 1247 { // ERROR_SUCCESS or ERROR_ALREADY_INITIALIZED
		return PairResult{
			Success:       true,
			Address:       mac,
			Method:        observedMethod,
			PresentedName: adapterInfo.PresentedName,
			PasskeyShown:  observedPasskey,
			Message:       fmt.Sprintf("Paired %s via Win32 BluetoothAuthenticateDeviceEx (%s) presenting PC name %q", mac, observedMethod, adapterInfo.PresentedName),
			DurationMs:    time.Since(start).Milliseconds(),
		}, nil
	}

	return PairResult{
		Success:       false,
		Address:       mac,
		Method:        observedMethod,
		PresentedName: adapterInfo.PresentedName,
		PasskeyShown:  observedPasskey,
		Message:       fmt.Sprintf("BluetoothAuthenticateDeviceEx failed with Win32 error code %d", ret),
		DurationMs:    time.Since(start).Milliseconds(),
	}, fmt.Errorf("Win32 pairing failed (code %d)", ret)
}

func (b *windowsBackend) Unpair(ctx context.Context, mac string) error {
	addrU64, err := parseWinBTAddr(mac)
	if err != nil {
		return err
	}
	ret, _, _ := procBluetoothRemoveDevice.Call(uintptr(unsafe.Pointer(&addrU64)))
	if ret != 0 {
		return fmt.Errorf("BluetoothRemoveDevice failed with Win32 code %d", ret)
	}
	return nil
}

func (b *windowsBackend) ProbeOPPChannel(ctx context.Context, mac string) (int, error) {
	addrU64, err := parseWinBTAddr(mac)
	if err != nil {
		return 0, err
	}
	hRadio, err := b.openFirstRadio()
	if err != nil {
		return 0, err
	}
	defer syscall.CloseHandle(hRadio)

	var dev btDeviceInfo
	dev.dwSize = uint32(unsafe.Sizeof(dev))
	dev.address = addrU64

	var count uint32 = 32
	guids := make([]windows.GUID, count)
	ret, _, _ := procBluetoothEnumerateInstalledServices.Call(
		uintptr(hRadio),
		uintptr(unsafe.Pointer(&dev)),
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&guids[0])),
	)
	if ret != 0 {
		return 0, fmt.Errorf("BluetoothEnumerateInstalledServices returned code %d (Winsock2 will still resolve OPP UUID 0x1105 on connect)", ret)
	}
	for i := uint32(0); i < count; i++ {
		if guids[i] == oppServiceGUID {
			return 0, nil // 0 = auto SDP channel resolution via SOCKADDR_BTH.serviceClassId
		}
	}
	return 0, fmt.Errorf("OBEX Object Push (0x1105) not listed in installed services for %s", mac)
}

func (b *windowsBackend) InspectLinkKey(ctx context.Context, mac string) (LinkKeyInfo, error) {
	norm, err := NormalizeMAC(mac)
	if err != nil {
		return LinkKeyInfo{}, err
	}
	adapter, _ := b.GetAdapterInfo(ctx)
	localHex := strings.ToLower(strings.ReplaceAll(adapter.Address, ":", ""))
	remoteHex := strings.ToLower(strings.ReplaceAll(norm, ":", ""))
	regPath := `SYSTEM\CurrentControlSet\Services\BTHPORT\Parameters\Keys\` + localHex

	k, err := registry.OpenKey(registry.LOCAL_MACHINE, regPath, registry.QUERY_VALUE)
	if err != nil {
		return LinkKeyInfo{
			Address:   norm,
			Available: false,
			Source:    `HKLM\` + regPath + `\` + remoteHex,
			Note:      "Registry key is restricted to NT AUTHORITY\\SYSTEM on Windows (even elevated Admin requires taking ownership, matching btserver WindowsBluetoothLinkKey.cs).",
		}, nil
	}
	defer k.Close()

	val, _, err := k.GetBinaryValue(remoteHex)
	if err != nil {
		return LinkKeyInfo{
			Address:   norm,
			Available: false,
			Source:    `HKLM\` + regPath + `\` + remoteHex,
			Note:      fmt.Sprintf("Link key value not found: %v", err),
		}, nil
	}
	return LinkKeyInfo{
		Address:   norm,
		Available: true,
		Source:    `HKLM\` + regPath + `\` + remoteHex,
		KeyHex:    strings.ToUpper(hex.EncodeToString(val)),
		Note:      "16-byte Windows BTHPORT Classic LinkKey.",
	}, nil
}

// buildSockaddrBth constructs the packed 30-byte Win32 SOCKADDR_BTH structure.
// Layout (pshpack1):
//
//	[0..2)   USHORT addressFamily (AF_BTH = 32)
//	[2..10)  BTH_ADDR btAddr (uint64 LE)
//	[10..26) GUID serviceClassId (16 bytes)
//	[26..30) ULONG port (uint32 LE; 0 = use serviceClassId SDP lookup)
func buildSockaddrBth(btAddr uint64, serviceGUID *windows.GUID, port uint32) [30]byte {
	var buf [30]byte
	binary.LittleEndian.PutUint16(buf[0:2], afBth)
	binary.LittleEndian.PutUint64(buf[2:10], btAddr)
	if serviceGUID != nil {
		binary.LittleEndian.PutUint32(buf[10:14], serviceGUID.Data1)
		binary.LittleEndian.PutUint16(buf[14:16], serviceGUID.Data2)
		binary.LittleEndian.PutUint16(buf[16:18], serviceGUID.Data3)
		copy(buf[18:26], serviceGUID.Data4[:])
	}
	binary.LittleEndian.PutUint32(buf[26:30], port)
	return buf
}

type winRFCOMMSocket struct {
	sock uintptr
}

func (s *winRFCOMMSocket) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n, _, err := procRecv.Call(s.sock, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), 0)
	if int32(n) == 0 {
		return 0, io.EOF
	}
	if int32(n) < 0 {
		return 0, fmt.Errorf("Winsock recv failed: %v", err)
	}
	return int(int32(n)), nil
}

func (s *winRFCOMMSocket) Write(p []byte) (int, error) {
	written := 0
	for written < len(p) {
		n, _, err := procSend.Call(s.sock, uintptr(unsafe.Pointer(&p[written])), uintptr(len(p)-written), 0)
		if int32(n) <= 0 {
			return written, fmt.Errorf("Winsock send failed: %v", err)
		}
		written += int(int32(n))
	}
	return written, nil
}

func (s *winRFCOMMSocket) Close() error {
	_, _, _ = procClosesocket.Call(s.sock)
	return nil
}

func (b *windowsBackend) DialOPP(ctx context.Context, mac string, channel int) (io.ReadWriteCloser, error) {
	ensureWSA()
	addrU64, err := parseWinBTAddr(mac)
	if err != nil {
		return nil, err
	}
	sock, _, err := procSocket.Call(afBth, sockStream, bthProtoRFCOMM)
	if sock == ^uintptr(0) {
		return nil, fmt.Errorf("Winsock2 AF_BTH socket failed: %v", err)
	}

	var sa [30]byte
	if channel > 0 {
		sa = buildSockaddrBth(addrU64, nil, uint32(channel))
	} else {
		g := oppServiceGUID
		sa = buildSockaddrBth(addrU64, &g, 0)
	}

	type connRes struct {
		ret uintptr
		err error
	}
	done := make(chan connRes, 1)
	go func() {
		r, _, e := procConnect.Call(sock, uintptr(unsafe.Pointer(&sa[0])), uintptr(len(sa)))
		done <- connRes{ret: r, err: e}
	}()

	select {
	case <-ctx.Done():
		_, _, _ = procClosesocket.Call(sock)
		return nil, ctx.Err()
	case res := <-done:
		if res.ret != 0 {
			_, _, _ = procClosesocket.Call(sock)
			return nil, fmt.Errorf("Winsock2 RFCOMM connect to %s failed: %v", mac, res.err)
		}
	}

	return &winRFCOMMSocket{sock: sock}, nil
}

func (b *windowsBackend) StartOPPListener(ctx context.Context, onConn func(InboundConn)) error {
	ensureWSA()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listenSock != 0 {
		return nil
	}

	sock, _, err := procSocket.Call(afBth, sockStream, bthProtoRFCOMM)
	if sock == ^uintptr(0) {
		return fmt.Errorf("Winsock2 AF_BTH listen socket failed: %v", err)
	}
	sa := buildSockaddrBth(0, nil, btPortAny)
	if r, _, e := procBind.Call(sock, uintptr(unsafe.Pointer(&sa[0])), uintptr(len(sa))); r != 0 {
		_, _, _ = procClosesocket.Call(sock)
		return fmt.Errorf("Winsock2 AF_BTH bind failed: %v", e)
	}
	if r, _, e := procListen.Call(sock, 4); r != 0 {
		_, _, _ = procClosesocket.Call(sock)
		return fmt.Errorf("Winsock2 AF_BTH listen failed: %v", e)
	}

	lCtx, cancel := context.WithCancel(ctx)
	b.listenSock = sock
	b.listenCancel = cancel

	go func() {
		defer func() {
			b.mu.Lock()
			if b.listenSock == sock {
				_, _, _ = procClosesocket.Call(sock)
				b.listenSock = 0
			}
			b.mu.Unlock()
		}()
		for {
			select {
			case <-lCtx.Done():
				return
			default:
			}
			var remote [30]byte
			remoteLen := int32(len(remote))
			clientSock, _, _ := procAccept.Call(sock, uintptr(unsafe.Pointer(&remote[0])), uintptr(unsafe.Pointer(&remoteLen)))
			if clientSock == ^uintptr(0) {
				if lCtx.Err() != nil {
					return
				}
				continue
			}
			remoteAddr := binary.LittleEndian.Uint64(remote[2:10])
			go onConn(InboundConn{
				RemoteMAC: formatWinBTAddr(remoteAddr),
				Stream:    &winRFCOMMSocket{sock: clientSock},
			})
		}
	}()
	return nil
}

func (b *windowsBackend) StopOPPListener() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.listenCancel != nil {
		b.listenCancel()
		b.listenCancel = nil
	}
	if b.listenSock != 0 {
		_, _, _ = procClosesocket.Call(b.listenSock)
		b.listenSock = 0
	}
	return nil
}

func formatWinBTAddr(addr uint64) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		byte(addr>>40), byte(addr>>32), byte(addr>>24),
		byte(addr>>16), byte(addr>>8), byte(addr))
}

func parseWinBTAddr(mac string) (uint64, error) {
	b, err := ParseMACBytes(mac)
	if err != nil {
		return 0, err
	}
	return uint64(b[0])<<40 | uint64(b[1])<<32 | uint64(b[2])<<24 |
		uint64(b[3])<<16 | uint64(b[4])<<8 | uint64(b[5]), nil
}
