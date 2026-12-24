package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/bluetooth"
	"github.com/shmuky/BluetoothStudio/internal/obex"
	"github.com/shmuky/BluetoothStudio/internal/updater"
)

// ActivityEntry records every user or IronHost-agent action for complete visibility.
type ActivityEntry struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Actor     string `json:"actor"`  // "user" or e.g. "ironhost-agent", "claude", etc.
	Source    string `json:"source"` // "ui" | "cli" | "api" | "system"
	Action    string `json:"action"`
	Intent    string `json:"intent,omitempty"`
	Target    string `json:"target,omitempty"`
	Status    string `json:"status"` // "running" | "ok" | "error" | "blocked"
	Summary   string `json:"summary,omitempty"`
}

// ExperimentRecord persists a single transfer experiment and its full packet trace.
type ExperimentRecord struct {
	ID        string              `json:"id"`
	Timestamp string              `json:"timestamp"`
	Actor     string              `json:"actor"`
	Intent    string              `json:"intent,omitempty"`
	Label     string              `json:"label,omitempty"`
	Report    obex.TransferReport `json:"report"`
}

// Event is pushed over SSE (/api/events) to live-sync the visible UI with agent/CLI actions.
type Event struct {
	Type      string      `json:"type"`
	Timestamp string      `json:"timestamp"`
	Payload   interface{} `json:"payload"`
}

// AutoPairStatus reports the state of the btserver-style 6-digit name-match auto-pair watcher.
type AutoPairStatus struct {
	Active      bool   `json:"active"`
	Code        string `json:"code,omitempty"`
	PIN         string `json:"pin,omitempty"`
	ExpiresAt   string `json:"expires_at,omitempty"`
	LastScanAt  string `json:"last_scan_at,omitempty"`
	LastMessage string `json:"last_message,omitempty"`
}

// ActiveTransferStatus exposes live progress of an ongoing OBEX push.
type ActiveTransferStatus struct {
	Active       bool    `json:"active"`
	Actor        string  `json:"actor,omitempty"`
	Intent       string  `json:"intent,omitempty"`
	TargetMAC    string  `json:"target_mac,omitempty"`
	FileName     string  `json:"file_name,omitempty"`
	BytesSent    int     `json:"bytes_sent"`
	TotalBytes   int     `json:"total_bytes"`
	PacketsSent  int     `json:"packets_sent"`
	LastStatus   string  `json:"last_status,omitempty"`
	StartedAt    string  `json:"started_at,omitempty"`
}

// StateSnapshot is the full studio state returned by GET /api/status and `btstudio status --json`.
type StateSnapshot struct {
	Version          string                     `json:"version"`
	Adapter          bluetooth.AdapterInfo      `json:"adapter"`
	PairedDevices    []bluetooth.DeviceInfo     `json:"paired_devices"`
	Discovered       []bluetooth.DeviceInfo     `json:"discovered_devices"`
	Config           obex.SendConfig            `json:"config"`
	BtServerDefaults obex.SendConfig            `json:"btserver_defaults"`
	Prefs            StudioPrefs                `json:"prefs"`
	Radar            RadarStatus                `json:"radar"`
	AgentLocked      bool                       `json:"agent_locked"`
	ActiveTransfer   ActiveTransferStatus       `json:"active_transfer"`
	ReceiverRunning  bool                       `json:"receiver_running"`
	AutoPair         AutoPairStatus             `json:"auto_pair"`
	RecentActivity   []ActivityEntry            `json:"recent_activity"`
	Experiments      []ExperimentRecord         `json:"experiments"`
	Sweeps           []SweepReport              `json:"sweeps"`
	Profiles         []PhoneProfile             `json:"profiles"`
	SavedConfigs     []SavedSendConfig          `json:"saved_configs"`
	Schedules        []ScheduleJob              `json:"schedules"`
	InboundFiles     []obex.InboundFile         `json:"inbound_files"`
	KnowledgeBase    []bluetooth.CapabilityItem `json:"knowledge_base"`
}

// Studio is the central coordinator shared between the desktop web UI and IronHost-agent CLI/API.
type Studio struct {
	mu              sync.RWMutex
	backend         bluetooth.Backend
	updater         *updater.Updater
	dataDir         string
	config          obex.SendConfig
	prefs           StudioPrefs
	radar           RadarStatus
	radarCancel     context.CancelFunc
	watchdogCancel  context.CancelFunc
	agentLocked     bool
	discovered      []bluetooth.DeviceInfo
	activity        []ActivityEntry
	experiments     []ExperimentRecord
	sweeps          []SweepReport
	profiles        map[string]PhoneProfile
	savedConfigs    []SavedSendConfig
	schedules       []ScheduleJob
	schedCancels    map[string]context.CancelFunc
	usedRandomNames map[string]struct{}
	inbound         []obex.InboundFile
	activeTransfer  ActiveTransferStatus
	transferCancel  context.CancelFunc
	receiverRunning bool
	autoPair        AutoPairStatus
	autoPairCancel  context.CancelFunc

	subMu sync.Mutex
	subs  map[chan Event]struct{}
}

// New creates a Studio instance backed by the given Bluetooth backend.
func New(backend bluetooth.Backend, dataDir string) *Studio {
	if dataDir == "" {
		home, _ := os.UserHomeDir()
		dataDir = filepath.Join(home, ".btstudio")
	}
	_ = os.MkdirAll(filepath.Join(dataDir, "inbound"), 0o755)

	s := &Studio{
		backend:         backend,
		updater:         updater.New(),
		dataDir:         dataDir,
		config:          obex.DefaultSendConfig(),
		prefs:           defaultStudioPrefs(),
		discovered:      []bluetooth.DeviceInfo{},
		activity:        []ActivityEntry{},
		experiments:     []ExperimentRecord{},
		sweeps:          []SweepReport{},
		profiles:        map[string]PhoneProfile{},
		savedConfigs:    []SavedSendConfig{},
		schedules:       []ScheduleJob{},
		schedCancels:    map[string]context.CancelFunc{},
		usedRandomNames: map[string]struct{}{},
		inbound:         []obex.InboundFile{},
		subs:            map[chan Event]struct{}{},
	}
	s.loadPersisted()
	if s.prefs.RadioWatchdog {
		s.startWatchdogLocked()
	}
	return s
}

func (s *Studio) loadPersisted() {
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "config.json")); err == nil {
		var cfg obex.SendConfig
		if json.Unmarshal(raw, &cfg) == nil {
			s.config = cfg.Normalize()
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "prefs.json")); err == nil {
		var p StudioPrefs
		if json.Unmarshal(raw, &p) == nil {
			s.prefs = p
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "experiments.json")); err == nil {
		var exps []ExperimentRecord
		if json.Unmarshal(raw, &exps) == nil {
			s.experiments = exps
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "profiles.json")); err == nil {
		var profs map[string]PhoneProfile
		if json.Unmarshal(raw, &profs) == nil && profs != nil {
			s.profiles = profs
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "saved_configs.json")); err == nil {
		var scs []SavedSendConfig
		if json.Unmarshal(raw, &scs) == nil {
			s.savedConfigs = scs
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "schedules.json")); err == nil {
		var jobs []ScheduleJob
		if json.Unmarshal(raw, &jobs) == nil {
			for i := range jobs {
				jobs[i].Running = false // schedules start stopped after process restart
				jobs[i].NextRunAt = ""
			}
			s.schedules = jobs
		}
	}
}

func (s *Studio) saveConfigLocked() {
	raw, _ := json.MarshalIndent(s.config, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "config.json"), raw, 0o644)
}

func (s *Studio) saveExperimentsLocked() {
	if len(s.experiments) > 100 {
		s.experiments = s.experiments[:100]
	}
	raw, _ := json.MarshalIndent(s.experiments, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "experiments.json"), raw, 0o644)
}

// Subscribe registers an SSE listener channel.
func (s *Studio) Subscribe() chan Event {
	ch := make(chan Event, 64)
	s.subMu.Lock()
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	return ch
}

// Unsubscribe removes an SSE listener channel.
func (s *Studio) Unsubscribe(ch chan Event) {
	s.subMu.Lock()
	delete(s.subs, ch)
	s.subMu.Unlock()
	close(ch)
}

// Publish broadcasts a live event to all connected UI clients.
func (s *Studio) Publish(eventType string, payload interface{}) {
	ev := Event{
		Type:      eventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Payload:   payload,
	}
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// CheckAgentAllowed returns an error if the user has locked out external/agent commands.
func (s *Studio) CheckAgentAllowed(actor, source, action, intent string) error {
	s.mu.RLock()
	locked := s.agentLocked
	s.mu.RUnlock()
	if locked && source != "ui" && actor != "user" {
		s.LogActivity(actor, source, action, intent, "", "blocked", "Blocked by user Agent Control Lock")
		return fmt.Errorf("agent control is currently locked by the user in Bluetooth Studio UI")
	}
	return nil
}

// SetAgentLocked toggles the user-controlled agent lock.
func (s *Studio) SetAgentLocked(locked bool) {
	s.mu.Lock()
	s.agentLocked = locked
	s.mu.Unlock()
	status := "unlocked"
	if locked {
		status = "locked"
	}
	s.LogActivity("user", "ui", "agent_lock", "Toggled agent control lock", "", "ok", "Agent control "+status)
	s.Publish("agent_lock", map[string]bool{"agent_locked": locked})
}

// LogActivity appends an entry to the live activity feed and broadcasts it to the UI.
func (s *Studio) LogActivity(actor, source, action, intent, target, status, summary string) ActivityEntry {
	if actor == "" {
		actor = "user"
	}
	if source == "" {
		source = "api"
	}
	entry := ActivityEntry{
		ID:        fmt.Sprintf("act-%d", time.Now().UnixNano()),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Actor:     actor,
		Source:    source,
		Action:    action,
		Intent:    intent,
		Target:    target,
		Status:    status,
		Summary:   summary,
	}
	s.mu.Lock()
	s.activity = append([]ActivityEntry{entry}, s.activity...)
	if len(s.activity) > 100 {
		s.activity = s.activity[:100]
	}
	s.mu.Unlock()
	s.Publish("activity", entry)
	return entry
}

// Snapshot returns the full current state for UI hydration or agent inspection.
func (s *Studio) Snapshot(ctx context.Context) StateSnapshot {
	adapter, _ := s.backend.GetAdapterInfo(ctx)
	paired, _ := s.backend.ListPaired(ctx)
	if paired == nil {
		paired = []bluetooth.DeviceInfo{}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return StateSnapshot{
		Version:          updater.Version,
		Adapter:          adapter,
		PairedDevices:    paired,
		Discovered:       nonNilCopy(s.discovered),
		Config:           s.config,
		BtServerDefaults: obex.DefaultSendConfig(),
		Prefs:            s.prefs,
		Radar:            s.radar,
		AgentLocked:      s.agentLocked,
		ActiveTransfer:   s.activeTransfer,
		ReceiverRunning:  s.receiverRunning,
		AutoPair:         s.autoPair,
		RecentActivity:   nonNilCopy(s.activity),
		Experiments:      nonNilCopy(s.experiments),
		Sweeps:           nonNilCopy(s.sweeps),
		Profiles:         s.listProfilesLocked(),
		SavedConfigs:     nonNilCopy(s.savedConfigs),
		Schedules:        nonNilCopy(s.schedules),
		InboundFiles:     nonNilCopy(s.inbound),
		KnowledgeBase:    bluetooth.DumbPhoneKnowledgeBase(),
	}
}

func nonNilCopy[T any](src []T) []T {
	out := make([]T, len(src))
	copy(out, src)
	return out
}

// UpdateConfig updates the active OBEX send config and live-syncs it to the UI.
func (s *Studio) UpdateConfig(cfg obex.SendConfig, actor, source, intent string) (obex.SendConfig, error) {
	if err := s.CheckAgentAllowed(actor, source, "update_config", intent); err != nil {
		return obex.SendConfig{}, err
	}
	norm := cfg.Normalize()
	s.mu.Lock()
	s.config = norm
	s.saveConfigLocked()
	s.mu.Unlock()
	s.LogActivity(actor, source, "update_config", intent, "", "ok",
		fmt.Sprintf("method=%s chunk=%dB delay=%dms pre_delay=%dms name_enc=%s",
			norm.Method, norm.ChunkSize, norm.InterChunkDelayMs, norm.PreSendDelayMs, norm.NameEncoding))
	s.Publish("config", norm)
	return norm, nil
}

// ResetDefaults restores exact btserver production defaults.
func (s *Studio) ResetDefaults(actor, source, intent string) (obex.SendConfig, error) {
	return s.UpdateConfig(obex.DefaultSendConfig(), actor, source, intent)
}

// SetPresentedName updates the local adapter presented name (live on Ubuntu/BlueZ).
func (s *Studio) SetPresentedName(ctx context.Context, name, actor, source, intent string) (bluetooth.AdapterInfo, error) {
	if err := s.CheckAgentAllowed(actor, source, "set_adapter_name", intent); err != nil {
		return bluetooth.AdapterInfo{}, err
	}
	info, err := s.backend.SetPresentedName(ctx, name)
	if err != nil {
		s.LogActivity(actor, source, "set_adapter_name", intent, name, "error", err.Error())
		return info, err
	}
	s.LogActivity(actor, source, "set_adapter_name", intent, name, "ok", fmt.Sprintf("Presented name set to %q", info.PresentedName))
	s.Publish("adapter", info)
	return info, nil
}

// SetRadioMode updates connectable/discoverable radio state.
func (s *Studio) SetRadioMode(ctx context.Context, connectable, discoverable bool, actor, source, intent string) (bluetooth.AdapterInfo, error) {
	if err := s.CheckAgentAllowed(actor, source, "set_radio_mode", intent); err != nil {
		return bluetooth.AdapterInfo{}, err
	}
	info, err := s.backend.SetRadioMode(ctx, connectable, discoverable)
	if err != nil {
		s.LogActivity(actor, source, "set_radio_mode", intent, "", "error", err.Error())
		return info, err
	}
	s.LogActivity(actor, source, "set_radio_mode", intent, "", "ok", fmt.Sprintf("connectable=%v discoverable=%v", info.Connectable, info.Discoverable))
	s.Publish("adapter", info)
	return info, nil
}

// RecoverRadio invokes OS-specific radio recovery.
func (s *Studio) RecoverRadio(ctx context.Context, actor, source, intent string) (string, error) {
	if err := s.CheckAgentAllowed(actor, source, "recover_radio", intent); err != nil {
		return "", err
	}
	msg, err := s.backend.RecoverRadio(ctx)
	if err != nil {
		s.LogActivity(actor, source, "recover_radio", intent, "", "error", err.Error())
		return "", err
	}
	s.LogActivity(actor, source, "recover_radio", intent, "", "ok", msg)
	if info, err := s.backend.GetAdapterInfo(ctx); err == nil {
		s.Publish("adapter", info)
	}
	return msg, nil
}

// Scan runs a Bluetooth Classic BR/EDR inquiry scan (auto-waking radio if off & enabled).
func (s *Studio) Scan(ctx context.Context, durationSec int, actor, source, intent string) ([]bluetooth.DeviceInfo, error) {
	if err := s.CheckAgentAllowed(actor, source, "scan", intent); err != nil {
		return nil, err
	}
	if _, _, err := s.EnsureRadioAwake(ctx, actor, source, "Auto-waking Bluetooth before Classic scan", false); err != nil {
		return nil, err
	}
	if durationSec <= 0 {
		durationSec = 8
	}
	s.LogActivity(actor, source, "scan", intent, "", "running", fmt.Sprintf("Scanning Classic BR/EDR devices for %ds...", durationSec))
	devs, err := s.backend.DiscoverClassic(ctx, durationSec)
	if err != nil {
		s.LogActivity(actor, source, "scan", intent, "", "error", err.Error())
		return nil, err
	}
	s.mu.Lock()
	s.discovered = devs
	s.mu.Unlock()
	s.LogActivity(actor, source, "scan", intent, "", "ok", fmt.Sprintf("Found %d Classic device(s)", len(devs)))
	s.Publish("discovered", devs)
	return devs, nil
}

// Pair pairs with a remote Bluetooth Classic device (auto-waking radio if off & enabled).
func (s *Studio) Pair(ctx context.Context, opts bluetooth.PairOptions, actor, source, intent string) (bluetooth.PairResult, error) {
	if err := s.CheckAgentAllowed(actor, source, "pair", intent); err != nil {
		return bluetooth.PairResult{}, err
	}
	if _, _, err := s.EnsureRadioAwake(ctx, actor, source, "Auto-waking Bluetooth before pairing", false); err != nil {
		return bluetooth.PairResult{}, err
	}
	if opts.TimeoutSec <= 0 {
		opts.TimeoutSec = 30
	}
	pCtx, cancel := context.WithTimeout(ctx, time.Duration(opts.TimeoutSec)*time.Second)
	defer cancel()

	s.LogActivity(actor, source, "pair", intent, opts.Address, "running",
		fmt.Sprintf("Pairing %s (pin=%q mitm=%v auto_accept=%v)", opts.Address, opts.PIN, opts.RequireMITM, opts.AutoAccept))
	res, err := s.backend.Pair(pCtx, opts)
	if err != nil {
		s.LogActivity(actor, source, "pair", intent, opts.Address, "error", err.Error())
		return res, err
	}
	s.LogActivity(actor, source, "pair", intent, res.Address, "ok", res.Message)
	if paired, err := s.backend.ListPaired(ctx); err == nil {
		s.Publish("paired", paired)
	}
	return res, nil
}

// Unpair removes an OS Bluetooth bond.
func (s *Studio) Unpair(ctx context.Context, mac, actor, source, intent string) error {
	if err := s.CheckAgentAllowed(actor, source, "unpair", intent); err != nil {
		return err
	}
	if err := s.backend.Unpair(ctx, mac); err != nil {
		s.LogActivity(actor, source, "unpair", intent, mac, "error", err.Error())
		return err
	}
	s.LogActivity(actor, source, "unpair", intent, mac, "ok", fmt.Sprintf("Removed bond for %s", mac))
	if paired, err := s.backend.ListPaired(ctx); err == nil {
		s.Publish("paired", paired)
	}
	return nil
}

// ProbeOPP probes a device's SDP record for OBEX Object Push (0x1105).
func (s *Studio) ProbeOPP(ctx context.Context, mac string) (int, error) {
	return s.backend.ProbeOPPChannel(ctx, mac)
}

// InspectLinkKey inspects OS link key storage for a paired device.
func (s *Studio) InspectLinkKey(ctx context.Context, mac string) (bluetooth.LinkKeyInfo, error) {
	return s.backend.InspectLinkKey(ctx, mac)
}

// StartAutoPair starts btserver's exact 6-digit device-name matching auto-pair watcher (5s scan loop).
func (s *Studio) StartAutoPair(code, pin string, minutes int, actor, source, intent string) (AutoPairStatus, error) {
	if err := s.CheckAgentAllowed(actor, source, "autopair_start", intent); err != nil {
		return AutoPairStatus{}, err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return AutoPairStatus{}, fmt.Errorf("auto-pair match name/code is required")
	}
	if pin == "" {
		pin = "0000"
	}
	if minutes <= 0 {
		minutes = 10
	}

	s.StopAutoPair()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(minutes)*time.Minute)
	exp := time.Now().Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339)

	s.mu.Lock()
	s.autoPairCancel = cancel
	s.autoPair = AutoPairStatus{
		Active:      true,
		Code:        code,
		PIN:         pin,
		ExpiresAt:   exp,
		LastMessage: fmt.Sprintf("Watching every 5s for phone named %q...", code),
	}
	status := s.autoPair
	s.mu.Unlock()

	s.LogActivity(actor, source, "autopair_start", intent, code, "running", status.LastMessage)
	s.Publish("autopair", status)

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				s.mu.Lock()
				s.autoPair.Active = false
				s.autoPair.LastMessage = "Auto-pair watch ended."
				st := s.autoPair
				s.mu.Unlock()
				s.Publish("autopair", st)
				return
			case <-ticker.C:
				devs, err := s.backend.DiscoverClassic(ctx, 4)
				now := time.Now().UTC().Format(time.RFC3339)
				if err != nil {
					s.updateAutoPairMsg(now, fmt.Sprintf("Scan error: %v", err))
					continue
				}
				for _, d := range devs {
					if strings.EqualFold(strings.TrimSpace(d.Name), code) {
						s.updateAutoPairMsg(now, fmt.Sprintf("Matched %s (%s) — pairing...", d.Name, d.Address))
						res, pErr := s.backend.Pair(ctx, bluetooth.PairOptions{
							Address:     d.Address,
							PIN:         pin,
							RequireMITM: false,
							AutoAccept:  true,
							Trust:       true,
							TimeoutSec:  25,
						})
						if pErr == nil && res.Success {
							s.mu.Lock()
							s.autoPair.Active = false
							s.autoPair.LastScanAt = now
							s.autoPair.LastMessage = "Paired! " + res.Message
							st := s.autoPair
							s.mu.Unlock()
							s.LogActivity("autopair", "system", "autopair_match", "", d.Address, "ok", res.Message)
							s.Publish("autopair", st)
							if paired, err := s.backend.ListPaired(context.Background()); err == nil {
								s.Publish("paired", paired)
							}
							cancel()
							return
						}
						s.updateAutoPairMsg(now, fmt.Sprintf("Pair attempt for %s not yet accepted (%v) — retrying...", d.Address, pErr))
					}
				}
				s.updateAutoPairMsg(now, fmt.Sprintf("Scanned %d device(s); waiting for %q...", len(devs), code))
			}
		}
	}()
	return status, nil
}

func (s *Studio) updateAutoPairMsg(ts, msg string) {
	s.mu.Lock()
	s.autoPair.LastScanAt = ts
	s.autoPair.LastMessage = msg
	st := s.autoPair
	s.mu.Unlock()
	s.Publish("autopair", st)
}

// StopAutoPair stops any active 6-digit auto-pair watcher.
func (s *Studio) StopAutoPair() {
	s.mu.Lock()
	if s.autoPairCancel != nil {
		s.autoPairCancel()
		s.autoPairCancel = nil
	}
	s.autoPair.Active = false
	st := s.autoPair
	s.mu.Unlock()
	s.Publish("autopair", st)
}

// AbortActive cancels any currently running OBEX transfer.
func (s *Studio) AbortActive(actor, source string) bool {
	s.mu.Lock()
	cancel := s.transferCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		s.LogActivity(actor, source, "abort_transfer", "User/agent aborted active transfer", "", "ok", "Canceled active OBEX transfer")
		return true
	}
	return false
}

// SendRequest describes a file push experiment (from real disk file, raw bytes, or synthetic generator).
type SendRequest struct {
	TargetMAC       string           `json:"target_mac"`
	FilePath        string           `json:"file_path,omitempty"`
	FileName        string           `json:"file_name,omitempty"`
	ContentBase64   string           `json:"content_base64,omitempty"`
	ContentText     string           `json:"content_text,omitempty"`
	SyntheticPreset string           `json:"synthetic_preset,omitempty"` // "prompt_0b" | "text_1kb" | "nokia_jpg" | "bin_100kb" | "bin_1mb" | "bin_5mb" | "custom_bytes"
	SyntheticBytes  int              `json:"synthetic_bytes,omitempty"`
	RandomName      bool             `json:"random_name,omitempty"`
	RandomNameLen   int              `json:"random_name_len,omitempty"`
	ExtensionMode   string           `json:"extension_mode,omitempty"` // "omit" | "auto" | "custom"
	CustomExtension string           `json:"custom_extension,omitempty"`
	Config          *obex.SendConfig `json:"config,omitempty"`
	Label           string           `json:"label,omitempty"`
	Actor           string           `json:"actor,omitempty"`
	Source          string           `json:"source,omitempty"`
	Intent          string           `json:"intent,omitempty"`
}

// RunSend executes a full OBEX Object Push experiment with live UI packet streaming and persistence.
func (s *Studio) RunSend(ctx context.Context, req SendRequest) (ExperimentRecord, error) {
	if err := s.CheckAgentAllowed(req.Actor, req.Source, "send_file", req.Intent); err != nil {
		return ExperimentRecord{}, err
	}
	mac, err := bluetooth.NormalizeMAC(req.TargetMAC)
	if err != nil {
		return ExperimentRecord{}, err
	}
	if _, _, err := s.EnsureRadioAwake(ctx, req.Actor, req.Source, "Auto-waking Bluetooth before OBEX transfer", false); err != nil {
		return ExperimentRecord{}, err
	}

	s.mu.RLock()
	cfg := s.config
	s.mu.RUnlock()
	if req.Config != nil {
		cfg = req.Config.Normalize()
		// Sync the config into studio state so the user sees the exact knobs the agent is testing!
		s.mu.Lock()
		s.config = cfg
		s.saveConfigLocked()
		s.mu.Unlock()
		s.Publish("config", cfg)
	}

	fileName, payload, err := resolvePayload(req)
	if err != nil {
		return ExperimentRecord{}, err
	}
	if req.RandomName {
		cfg.NameOverride = s.GenerateUniqueRandomName(req.RandomNameLen, req.ExtensionMode, req.CustomExtension, fileName)
		fileName = cfg.NameOverride
	} else if cfg.NameOverride != "" {
		fileName = cfg.NameOverride
	}

	timeout := cfg.ResolvePushTimeout(len(payload))
	tCtx, cancel := context.WithTimeout(ctx, timeout+time.Duration(cfg.PreSendDelayMs)*time.Millisecond+15*time.Second)

	s.mu.Lock()
	if s.activeTransfer.Active {
		s.mu.Unlock()
		cancel()
		return ExperimentRecord{}, fmt.Errorf("another OBEX transfer is already in progress (abort it first)")
	}
	s.transferCancel = cancel
	s.activeTransfer = ActiveTransferStatus{
		Active:     true,
		Actor:      req.Actor,
		Intent:     req.Intent,
		TargetMAC:  mac,
		FileName:   fileName,
		TotalBytes: len(payload),
		StartedAt:  time.Now().UTC().Format(time.RFC3339),
		LastStatus: "preparing",
	}
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.activeTransfer.Active = false
		s.transferCancel = nil
		st := s.activeTransfer
		s.mu.Unlock()
		s.Publish("transfer_status", st)
	}()

	s.LogActivity(req.Actor, req.Source, "send_file", req.Intent, mac, "running",
		fmt.Sprintf("Sending %q (%d bytes, method=%s, chunk=%dB, delay=%dms)",
			fileName, len(payload), cfg.Method, cfg.ChunkSize, cfg.InterChunkDelayMs))
	s.Publish("transfer_status", s.activeTransfer)

	// Optional pre-send settle delay (btserver default 2500ms)
	if cfg.PreSendDelayMs > 0 {
		s.updateTransferStatus(0, 0, fmt.Sprintf("pre-send settle delay (%dms)...", cfg.PreSendDelayMs))
		select {
		case <-tCtx.Done():
			return ExperimentRecord{}, tCtx.Err()
		case <-time.After(time.Duration(cfg.PreSendDelayMs) * time.Millisecond):
		}
	}

	var report obex.TransferReport
	attempts := cfg.MaxRetries
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		s.updateTransferStatus(0, 0, fmt.Sprintf("connecting RFCOMM OPP (attempt %d/%d)...", attempt, attempts))
		stream, err := s.backend.DialOPP(tCtx, mac, cfg.RFCOMMChannel)
		if err != nil {
			report = obex.TransferReport{
				Success:      false,
				Error:        err.Error(),
				TargetMAC:    mac,
				FileNameSent: fileName,
				PayloadBytes: len(payload),
				Config:       cfg,
			}
			if attempt < attempts {
				backoff := time.Duration(cfg.RetryBaseBackoffMs+(attempt-1)*1000) * time.Millisecond
				s.updateTransferStatus(0, 0, fmt.Sprintf("connect failed (%v), retrying in %v...", err, backoff))
				select {
				case <-tCtx.Done():
					break
				case <-time.After(backoff):
					continue
				}
			}
			break
		}

		report = obex.Push(tCtx, stream, mac, fileName, payload, cfg, func(tr obex.PacketTrace) {
			s.updateTransferStatus(tr.Offset+tr.BodyBytes, tr.Index, fmt.Sprintf("%s -> %s (%.1fms)", tr.Phase, tr.ResponseName, tr.AckWaitMs))
			s.Publish("packet", tr)
		})
		_ = stream.Close()

		if report.Success || tCtx.Err() != nil {
			break
		}
		if attempt < attempts {
			backoff := time.Duration(cfg.RetryBaseBackoffMs+(attempt-1)*1000) * time.Millisecond
			select {
			case <-tCtx.Done():
				break
			case <-time.After(backoff):
			}
		}
	}

	rec := ExperimentRecord{
		ID:        fmt.Sprintf("exp-%d", time.Now().UnixMilli()),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Actor:     req.Actor,
		Intent:    req.Intent,
		Label:     req.Label,
		Report:    report,
	}
	if rec.Actor == "" {
		rec.Actor = "user"
	}

	s.mu.Lock()
	s.experiments = append([]ExperimentRecord{rec}, s.experiments...)
	s.saveExperimentsLocked()
	s.mu.Unlock()
	s.updateProfileFromReport(report)

	if report.Success {
		s.LogActivity(req.Actor, req.Source, "send_file", req.Intent, mac, "ok",
			fmt.Sprintf("Sent %q (%dB) in %.0fms (%.1f KB/s, %d packets, phone maxPkt=%d)",
				report.FileNameSent, report.PayloadBytes, report.TotalDurationMs, report.AvgThroughputKB, report.PacketCount, report.NegotiatedMaxPkt))
	} else {
		s.LogActivity(req.Actor, req.Source, "send_file", req.Intent, mac, "error", report.Error)
	}
	s.Publish("experiment", rec)
	return rec, nil
}

func (s *Studio) updateTransferStatus(sent, pkts int, last string) {
	s.mu.Lock()
	s.activeTransfer.BytesSent = sent
	s.activeTransfer.PacketsSent = pkts
	s.activeTransfer.LastStatus = last
	st := s.activeTransfer
	s.mu.Unlock()
	s.Publish("transfer_status", st)
}

// StartReceiver binds the inbound OBEX OPP listener (Phone -> PC).
func (s *Studio) StartReceiver(actor, source, intent string) error {
	if err := s.CheckAgentAllowed(actor, source, "start_receiver", intent); err != nil {
		return err
	}
	err := s.backend.StartOPPListener(context.Background(), func(conn bluetooth.InboundConn) {
		defer conn.Stream.Close()
		s.LogActivity("phone", "system", "inbound_push", "", conn.RemoteMAC, "running", "Phone connected to OBEX OPP listener")
		rec, data, err := obex.Receive(conn.Stream, conn.RemoteMAC, obex.DefaultLocalMaxPacket)
		if err != nil {
			s.LogActivity("phone", "system", "inbound_push", "", conn.RemoteMAC, "error", err.Error())
			return
		}
		savePath := filepath.Join(s.dataDir, "inbound", fmt.Sprintf("%d_%s", time.Now().Unix(), rec.SafeName))
		if err := os.WriteFile(savePath, data, 0o644); err == nil {
			rec.SavedPath = savePath
		}
		if len(data) > 0 && len(data) <= 4096 {
			rec.PreviewText = string(data)
		}
		s.mu.Lock()
		s.inbound = append([]obex.InboundFile{rec}, s.inbound...)
		if len(s.inbound) > 50 {
			s.inbound = s.inbound[:50]
		}
		s.mu.Unlock()
		s.LogActivity("phone", "system", "inbound_push", "", conn.RemoteMAC, "ok",
			fmt.Sprintf("Received %q (%d bytes, %d packets, phone maxPkt=%d)", rec.RawName, rec.Size, rec.PacketCount, rec.RemoteMaxPkt))
		s.Publish("inbound_file", rec)
	})
	if err != nil {
		s.LogActivity(actor, source, "start_receiver", intent, "", "error", err.Error())
		return err
	}
	s.mu.Lock()
	s.receiverRunning = true
	s.mu.Unlock()
	s.LogActivity(actor, source, "start_receiver", intent, "", "ok", "OBEX OPP inbound receiver listening (UUID 0x1105)")
	s.Publish("receiver", map[string]bool{"running": true})
	return nil
}

// StopReceiver stops the inbound OBEX OPP listener.
func (s *Studio) StopReceiver(actor, source, intent string) error {
	if err := s.CheckAgentAllowed(actor, source, "stop_receiver", intent); err != nil {
		return err
	}
	_ = s.backend.StopOPPListener()
	s.mu.Lock()
	s.receiverRunning = false
	s.mu.Unlock()
	s.LogActivity(actor, source, "stop_receiver", intent, "", "ok", "Stopped OBEX OPP inbound receiver")
	s.Publish("receiver", map[string]bool{"running": false})
	return nil
}

// CheckUpdate checks the dedicated Iron release URL for updates.
func (s *Studio) CheckUpdate(ctx context.Context) updater.CheckResult {
	return s.updater.Check(ctx)
}

// ApplyUpdate downloads and applies a verified update from the dedicated Iron release URL.
func (s *Studio) ApplyUpdate(ctx context.Context, actor, source, intent string) (updater.CheckResult, error) {
	if err := s.CheckAgentAllowed(actor, source, "apply_update", intent); err != nil {
		return updater.CheckResult{}, err
	}
	s.LogActivity(actor, source, "apply_update", intent, s.updater.BaseURL, "running", "Checking and applying signed Iron update...")
	res, err := s.updater.Apply(ctx)
	if err != nil {
		s.LogActivity(actor, source, "apply_update", intent, s.updater.BaseURL, "error", err.Error())
		return res, err
	}
	s.LogActivity(actor, source, "apply_update", intent, res.LatestVersion, "ok", "Update applied — restart Bluetooth Studio to run "+res.LatestVersion)
	return res, nil
}

func resolvePayload(req SendRequest) (string, []byte, error) {
	if req.FilePath != "" {
		b, err := os.ReadFile(req.FilePath)
		if err != nil {
			return "", nil, fmt.Errorf("read file %q: %w", req.FilePath, err)
		}
		name := req.FileName
		if name == "" {
			name = filepath.Base(req.FilePath)
		}
		return name, b, nil
	}
	if req.ContentBase64 != "" {
		b, err := decodeBase64(req.ContentBase64)
		if err != nil {
			return "", nil, fmt.Errorf("decode content_base64: %w", err)
		}
		name := req.FileName
		if name == "" {
			name = "upload.bin"
		}
		return name, b, nil
	}
	if req.ContentText != "" {
		name := req.FileName
		if name == "" {
			name = "note.txt"
		}
		return name, []byte(req.ContentText), nil
	}
	switch req.SyntheticPreset {
	case "prompt_0b":
		name := req.FileName
		if name == "" {
			name = "Hello Nokia"
		}
		return name, []byte{}, nil
	case "text_1kb":
		name := req.FileName
		if name == "" {
			name = "test_1kb.txt"
		}
		return name, bytes.Repeat([]byte("Bluetooth Studio Nokia S30+ OBEX Test Line.\r\n"), 24)[:1024], nil
	case "nokia_jpg", "":
		name := req.FileName
		if name == "" {
			name = "nokia_240x320.jpg"
		}
		return name, generateNokiaTestJPEG(), nil
	case "bin_100kb":
		name := req.FileName
		if name == "" {
			name = "chunk_test_100kb.bin"
		}
		return name, generatePatternBytes(100 * 1024), nil
	case "bin_1mb":
		name := req.FileName
		if name == "" {
			name = "chunk_test_1mb.bin"
		}
		return name, generatePatternBytes(1024 * 1024), nil
	case "bin_5mb":
		name := req.FileName
		if name == "" {
			name = "chunk_test_5mb.bin"
		}
		return name, generatePatternBytes(5 * 1024 * 1024), nil
	case "custom_bytes":
		sz := req.SyntheticBytes
		if sz < 0 {
			sz = 0
		}
		if sz > 50*1024*1024 {
			sz = 50 * 1024 * 1024
		}
		name := req.FileName
		if name == "" {
			name = fmt.Sprintf("test_%dB.bin", sz)
		}
		return name, generatePatternBytes(sz), nil
	default:
		return "", nil, fmt.Errorf("unknown synthetic_preset %q", req.SyntheticPreset)
	}
}

func generatePatternBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

// generateNokiaTestJPEG creates a valid 240x320 JPEG matching Nokia 3210 4G display dimensions from btserver.
func generateNokiaTestJPEG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 240, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 240; x++ {
			c := color.RGBA{R: 15, G: 23, B: 42, A: 255}
			if x < 8 || x >= 232 || y < 8 || y >= 312 {
				c = color.RGBA{R: 56, G: 189, B: 248, A: 255}
			} else if (x/24+y/24)%2 == 0 {
				c = color.RGBA{R: 30, G: 41, B: 59, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
}
