package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/bluetooth"
	"github.com/shmuky/BluetoothStudio/internal/obex"
)

// StudioPrefs stores user-toggleable smart radio and radar automation settings.
type StudioPrefs struct {
	AutoWakeBluetooth bool `json:"auto_wake_bluetooth"` // Auto-power-on BT radio when off before Scan/Pair/Send
	RadioWatchdog     bool `json:"radio_watchdog"`      // Poll every 5s and auto-recover if radio sleeps/drops
	RadarIntervalSec  int  `json:"radar_interval_sec"`  // Background Classic radar scan cadence (default 12s)
}

func defaultStudioPrefs() StudioPrefs {
	return StudioPrefs{
		AutoWakeBluetooth: true,
		RadioWatchdog:     false,
		RadarIntervalSec:  12,
	}
}

// RadarStatus reports live state of the continuous Bluetooth Classic device radar.
type RadarStatus struct {
	Running     bool   `json:"running"`
	IntervalSec int    `json:"interval_sec"`
	LastScanAt  string `json:"last_scan_at,omitempty"`
	FoundCount  int    `json:"found_count"`
	DumbPhones  int    `json:"dumb_phones"`
	Message     string `json:"message,omitempty"`
}

// PhoneProfile remembers discovered OBEX/Bluetooth limits for a specific phone MAC.
type PhoneProfile struct {
	MAC                 string            `json:"mac"`
	Name                string            `json:"name"`
	UpdatedAt           string            `json:"updated_at"`
	SupportsOPP         bool              `json:"supports_opp"`
	OPPChannel          int               `json:"opp_channel,omitempty"`
	NegotiatedMaxPacket int               `json:"negotiated_max_packet,omitempty"`
	BestChunkSize       int               `json:"best_chunk_size,omitempty"`
	BestDelayMs         int               `json:"best_delay_ms"`
	PeakThroughputKB    float64           `json:"peak_throughput_kbps,omitempty"`
	MaxFilenameChars    int               `json:"max_filename_chars,omitempty"`
	MaxFileBytes        int               `json:"max_file_bytes,omitempty"`
	AllowedChars        []string          `json:"allowed_chars,omitempty"`
	BlockedChars        map[string]string `json:"blocked_chars,omitempty"`
	NeedsUTF16BOM       *bool             `json:"needs_utf16_bom,omitempty"`
	NeedsLengthHeader   *bool             `json:"needs_length_header,omitempty"`
	SupportsMultiFile   *bool             `json:"supports_multi_file,omitempty"`
	Notes               string            `json:"notes,omitempty"`
}

// SweepStepResult is one trial inside a Limit-Finder Sweep.
type SweepStepResult struct {
	Step             int     `json:"step"`
	Name             string  `json:"name"`
	Success          bool    `json:"success"`
	Error            string  `json:"error,omitempty"`
	DurationMs       float64 `json:"duration_ms"`
	ThroughputKB     float64 `json:"throughput_kbps"`
	DataThroughputKB float64 `json:"data_throughput_kbps,omitempty"`
	SRMNegotiated    bool    `json:"srm_negotiated,omitempty"`
	PostPingAlive    *bool   `json:"post_ping_alive,omitempty"`
	PostPingMs       float64 `json:"post_ping_ms,omitempty"`
	CrashDetected    bool    `json:"crash_detected,omitempty"`
	RebootRecoveryS  float64 `json:"reboot_recovery_s,omitempty"`
	NegotiatedMP     int     `json:"negotiated_max_packet"`
	ChunkSize        int     `json:"chunk_size"`
	DelayMs          int     `json:"delay_ms"`
	FileNameSent     string  `json:"file_name_sent"`
	PayloadBytes     int     `json:"payload_bytes"`
}

// SweepReport summarizes a full automated limit-finder sweep.
type SweepReport struct {
	ID                  string            `json:"id"`
	Suite               string            `json:"suite"`
	TargetMAC           string            `json:"target_mac"`
	StartedAt           string            `json:"started_at"`
	CompletedAt         string            `json:"completed_at"`
	TotalSteps          int               `json:"total_steps"`
	PassedSteps         int               `json:"passed_steps"`
	NegotiatedMaxPacket int               `json:"negotiated_max_packet,omitempty"`
	PeakThroughputKB    float64           `json:"peak_throughput_kbps"`
	BestChunkSize       int               `json:"best_chunk_size,omitempty"`
	BestDelayMs         int               `json:"best_delay_ms"`
	MaxFilenameChars    int               `json:"max_filename_chars,omitempty"`
	MaxFileBytes        int               `json:"max_file_bytes,omitempty"`
	AllowedChars        []string          `json:"allowed_chars,omitempty"`
	BlockedChars        map[string]string `json:"blocked_chars,omitempty"`
	LimitReached        string            `json:"limit_reached,omitempty"`
	CrashCulprit        string            `json:"crash_culprit,omitempty"`
	Steps               []SweepStepResult `json:"steps"`
}

// AutoFindResult is returned by one-click "Auto-Find My Phone".
type AutoFindResult struct {
	WokeRadio   bool                   `json:"woke_radio"`
	WakeMessage string                 `json:"wake_message,omitempty"`
	Devices     []bluetooth.DeviceInfo `json:"devices"`
	Recommended *bluetooth.DeviceInfo  `json:"recommended,omitempty"`
}

// UpdatePrefs persists StudioPrefs and starts/stops the background Radio Watchdog.
func (s *Studio) UpdatePrefs(prefs StudioPrefs, actor, source, intent string) (StudioPrefs, error) {
	if err := s.CheckAgentAllowed(actor, source, "update_prefs", intent); err != nil {
		return StudioPrefs{}, err
	}
	if prefs.RadarIntervalSec < 5 {
		prefs.RadarIntervalSec = 5
	}
	if prefs.RadarIntervalSec > 120 {
		prefs.RadarIntervalSec = 120
	}
	s.mu.Lock()
	s.prefs = prefs
	raw, _ := json.MarshalIndent(prefs, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "prefs.json"), raw, 0o644)
	s.mu.Unlock()

	if prefs.RadioWatchdog {
		s.startWatchdogLocked()
	} else {
		s.stopWatchdogLocked()
	}
	s.LogActivity(actor, source, "update_prefs", intent, "", "ok",
		fmt.Sprintf("auto_wake=%v watchdog=%v radar_interval=%ds", prefs.AutoWakeBluetooth, prefs.RadioWatchdog, prefs.RadarIntervalSec))
	s.Publish("prefs", prefs)
	return prefs, nil
}

// EnsureRadioAwake checks if Bluetooth is off and automatically wakes it when AutoWakeBluetooth is enabled.
func (s *Studio) EnsureRadioAwake(ctx context.Context, actor, source, intent string, forceWake bool) (bool, string, error) {
	info, _ := s.backend.GetAdapterInfo(ctx)
	if info.PowerState == "on" && info.Available {
		return false, "", nil
	}
	s.mu.RLock()
	allowAuto := s.prefs.AutoWakeBluetooth
	s.mu.RUnlock()
	if !forceWake && !allowAuto {
		return false, "", fmt.Errorf("Bluetooth radio is %s (enable Auto-Wake or click Wake Bluetooth)", info.PowerState)
	}

	s.LogActivity(actor, source, "radio_wake", intent, info.HardwareName, "running", "Bluetooth is OFF — auto-waking radio...")
	msg, err := s.backend.RecoverRadio(ctx)
	if err != nil {
		s.LogActivity(actor, source, "radio_wake", intent, info.HardwareName, "error", err.Error())
		return false, "", err
	}
	if updated, err := s.backend.GetAdapterInfo(ctx); err == nil {
		s.Publish("adapter", updated)
	}
	s.LogActivity(actor, source, "radio_wake", intent, info.HardwareName, "ok", msg)
	return true, msg, nil
}

func (s *Studio) startWatchdogLocked() {
	s.mu.Lock()
	if s.watchdogCancel != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.watchdogCancel = cancel
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.mu.RLock()
				busy := s.activeTransfer.Active
				s.mu.RUnlock()
				if busy {
					continue
				}
				info, _ := s.backend.GetAdapterInfo(ctx)
				if info.PowerState != "on" && info.HardwarePresent {
					_, _, _ = s.EnsureRadioAwake(ctx, "watchdog", "system", "Radio Watchdog detected powered-off adapter", true)
				}
			}
		}
	}()
}

func (s *Studio) stopWatchdogLocked() {
	s.mu.Lock()
	if s.watchdogCancel != nil {
		s.watchdogCancel()
		s.watchdogCancel = nil
	}
	s.mu.Unlock()
}

// StartRadar launches the continuous Classic BR/EDR device radar (auto-pauses during transfers).
func (s *Studio) StartRadar(intervalSec int, actor, source, intent string) (RadarStatus, error) {
	if err := s.CheckAgentAllowed(actor, source, "radar_start", intent); err != nil {
		return RadarStatus{}, err
	}
	if intervalSec <= 0 {
		s.mu.RLock()
		intervalSec = s.prefs.RadarIntervalSec
		s.mu.RUnlock()
	}
	if intervalSec < 6 {
		intervalSec = 6
	}

	s.StopRadar("system", "system", "")
	ctx, cancel := context.WithCancel(context.Background())

	s.mu.Lock()
	s.radarCancel = cancel
	s.radar = RadarStatus{
		Running:     true,
		IntervalSec: intervalSec,
		Message:     fmt.Sprintf("Live Classic radar running every %ds...", intervalSec),
	}
	st := s.radar
	s.mu.Unlock()

	s.LogActivity(actor, source, "radar_start", intent, "", "ok", st.Message)
	s.Publish("radar", st)

	go func() {
		runOnce := func() {
			s.mu.RLock()
			busy := s.activeTransfer.Active
			s.mu.RUnlock()
			if busy {
				return
			}
			_, _, _ = s.EnsureRadioAwake(ctx, "radar", "system", "Auto-waking Bluetooth for live radar", false)
			devs, err := s.backend.DiscoverClassic(ctx, 5)
			now := time.Now().UTC().Format(time.RFC3339)
			if err != nil {
				s.mu.Lock()
				s.radar.LastScanAt = now
				s.radar.Message = "Radar scan waiting: " + err.Error()
				cur := s.radar
				s.mu.Unlock()
				s.Publish("radar", cur)
				return
			}
			dumbCount := 0
			for i := range devs {
				if devs[i].IsLikelyDumbPhone {
					dumbCount++
				}
			}
			s.mu.Lock()
			s.discovered = devs
			s.radar.LastScanAt = now
			s.radar.FoundCount = len(devs)
			s.radar.DumbPhones = dumbCount
			s.radar.Message = fmt.Sprintf("Found %d Classic device(s), %d likely dumb phone(s)", len(devs), dumbCount)
			cur := s.radar
			s.mu.Unlock()
			s.Publish("discovered", devs)
			s.Publish("radar", cur)
		}

		runOnce()
		ticker := time.NewTicker(time.Duration(intervalSec) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()

	return st, nil
}

// StopRadar stops the background Classic device radar.
func (s *Studio) StopRadar(actor, source, intent string) RadarStatus {
	s.mu.Lock()
	if s.radarCancel != nil {
		s.radarCancel()
		s.radarCancel = nil
	}
	s.radar.Running = false
	s.radar.Message = "Radar stopped."
	st := s.radar
	s.mu.Unlock()
	if actor != "" && actor != "system" {
		s.LogActivity(actor, source, "radar_stop", intent, "", "ok", "Stopped live Classic radar")
	}
	s.Publish("radar", st)
	return st
}

// AutoFindPhone wakes Bluetooth if off, runs Classic discovery + paired merge, probes OPP, and picks the best dumb phone.
func (s *Studio) AutoFindPhone(ctx context.Context, actor, source, intent string) (AutoFindResult, error) {
	if err := s.CheckAgentAllowed(actor, source, "auto_find_phone", intent); err != nil {
		return AutoFindResult{}, err
	}
	woke, wakeMsg, err := s.EnsureRadioAwake(ctx, actor, source, "Auto-waking Bluetooth to find dumb phone", true)
	if err != nil {
		return AutoFindResult{}, err
	}

	s.LogActivity(actor, source, "auto_find_phone", intent, "", "running", "Scanning Classic devices and probing OBEX OPP (0x1105)...")
	paired, _ := s.backend.ListPaired(ctx)
	disc, _ := s.backend.DiscoverClassic(ctx, 6)

	byMAC := map[string]bluetooth.DeviceInfo{}
	for _, d := range paired {
		byMAC[d.Address] = d
	}
	for _, d := range disc {
		if existing, ok := byMAC[d.Address]; ok {
			d.Paired = d.Paired || existing.Paired
			d.Authenticated = d.Authenticated || existing.Authenticated
			d.Trusted = d.Trusted || existing.Trusted
			if d.Name == "" {
				d.Name = existing.Name
			}
		}
		byMAC[d.Address] = d
	}

	merged := make([]bluetooth.DeviceInfo, 0, len(byMAC))
	var best *bluetooth.DeviceInfo
	bestScore := -1

	for _, d := range byMAC {
		// Probe OPP on paired likely dumb phones
		if d.Paired && (d.IsLikelyDumbPhone || d.SupportsOPP == nil) {
			if ch, pErr := s.backend.ProbeOPPChannel(ctx, d.Address); pErr == nil {
				ok := true
				d.SupportsOPP = &ok
				d.OPPChannel = ch
			}
		}
		bluetooth.ClassifyDumbPhone(&d)
		score := 0
		if d.IsLikelyDumbPhone {
			score += 50
		}
		if d.SupportsOPP != nil && *d.SupportsOPP {
			score += 40
		}
		if d.Paired {
			score += 20
		}
		if strings.Contains(strings.ToLower(d.Name), "nokia") {
			score += 30
		}
		merged = append(merged, d)
		if score > bestScore {
			cp := d
			best = &cp
			bestScore = score
		}
	}

	s.mu.Lock()
	s.discovered = merged
	s.mu.Unlock()
	s.Publish("discovered", merged)
	if paired2, err := s.backend.ListPaired(ctx); err == nil {
		s.Publish("paired", paired2)
	}

	summary := fmt.Sprintf("Auto-find complete: %d device(s)", len(merged))
	if best != nil {
		summary += fmt.Sprintf(" · recommended: %s (%s)", best.Name, best.Address)
	}
	s.LogActivity(actor, source, "auto_find_phone", intent, "", "ok", summary)
	return AutoFindResult{
		WokeRadio:   woke,
		WakeMessage: wakeMsg,
		Devices:     merged,
		Recommended: best,
	}, nil
}

// RunSweep executes an automated or adaptive limit-finder sweep and updates the phone's saved profile.
func (s *Studio) RunSweep(ctx context.Context, mac, suite, actor, source, intent string) (SweepReport, error) {
	if err := s.CheckAgentAllowed(actor, source, "run_sweep", intent); err != nil {
		return SweepReport{}, err
	}
	normMAC, err := bluetooth.NormalizeMAC(mac)
	if err != nil {
		return SweepReport{}, err
	}
	if _, _, err := s.EnsureRadioAwake(ctx, actor, source, "Auto-waking Bluetooth for limit sweep", false); err != nil {
		return SweepReport{}, err
	}

	s.mu.RLock()
	prevProfile := s.profiles[normMAC]
	s.mu.RUnlock()

	rep := SweepReport{
		ID:           fmt.Sprintf("sweep-%d", time.Now().UnixMilli()),
		Suite:        suite,
		TargetMAC:    normMAC,
		StartedAt:    time.Now().UTC().Format(time.RFC3339),
		AllowedChars: []string{},
		BlockedChars: map[string]string{},
		Steps:        make([]SweepStepResult, 0, 16),
	}

	base := obex.DefaultSendConfig()
	base.PreSendDelayMs = 600

	runTrial := func(stepIdx int, name, preset string, numBytes int, cfg obex.SendConfig) SweepStepResult {
		exp, sendErr := s.RunSend(ctx, SendRequest{
			TargetMAC:       normMAC,
			SyntheticPreset: preset,
			SyntheticBytes:  numBytes,
			Config:          &cfg,
			Label:           fmt.Sprintf("Auto %s #%d: %s", suite, stepIdx, name),
			Actor:           actor,
			Source:          source,
			Intent:          fmt.Sprintf("Auto-test %s step %d (%s)", suite, stepIdx, name),
		})
		st := SweepStepResult{
			Step:         stepIdx,
			Name:         name,
			ChunkSize:    cfg.ChunkSize,
			DelayMs:      cfg.InterChunkDelayMs,
			FileNameSent: cfg.NameOverride,
			PayloadBytes: numBytes,
		}
		if sendErr != nil {
			st.Error = sendErr.Error()
		} else {
			st.Success = exp.Report.Success
			st.Error = exp.Report.Error
			st.DurationMs = exp.Report.TotalDurationMs
			st.ThroughputKB = exp.Report.AvgThroughputKB
			st.DataThroughputKB = exp.Report.DataThroughputKB
			st.SRMNegotiated = exp.Report.SRMNegotiated
			st.NegotiatedMP = exp.Report.NegotiatedMaxPkt
			st.PayloadBytes = exp.Report.PayloadBytes
			if st.NegotiatedMP > 0 {
				rep.NegotiatedMaxPacket = st.NegotiatedMP
			}
			if st.Success {
				rep.PassedSteps++
				if st.ThroughputKB > rep.PeakThroughputKB {
					rep.PeakThroughputKB = st.ThroughputKB
					rep.BestChunkSize = st.ChunkSize
					rep.BestDelayMs = st.DelayMs
				}
			}
		}
		rep.Steps = append(rep.Steps, st)
		rep.TotalSteps = len(rep.Steps)
		s.Publish("sweep_progress", rep)
		return st
	}

	makeNameOfLen := func(n int) string {
		prefix := fmt.Sprintf("len%04d_", n)
		pad := n - len(prefix) - 4
		if pad < 1 {
			pad = 1
		}
		return prefix + strings.Repeat("a", pad) + ".txt"
	}

	s.LogActivity(actor, source, "run_sweep", intent, normMAC, "running", fmt.Sprintf("Running adaptive %s auto-test...", suite))
	s.Publish("sweep_progress", rep)

	switch suite {
	case "filename_escalate":
		// Resume from last saved passing length (or start at 64) and escalate until failure, then binary search!
		low := prevProfile.MaxFilenameChars
		if low < 64 {
			low = 64
		}
		cur := low
		lastPass := 0
		firstFail := 0
		step := 0

		for cur <= 1024 && ctx.Err() == nil {
			step++
			c := base
			c.Method = obex.MethodPromptOnlyProbe
			c.NameOverride = makeNameOfLen(cur)
			res := runTrial(step, fmt.Sprintf("%d chars", len(c.NameOverride)), "prompt_0b", 0, c)
			if res.Success {
				lastPass = len(c.NameOverride)
				rep.MaxFilenameChars = lastPass
				if cur < 256 {
					cur += 32
				} else {
					cur += 64
				}
			} else {
				firstFail = len(c.NameOverride)
				break
			}
		}

		// Binary search between lastPass and firstFail to find the exact 1-char ceiling
		if lastPass > 0 && firstFail > lastPass+1 {
			lo, hi := lastPass, firstFail
			for hi-lo > 1 && ctx.Err() == nil {
				mid := (lo + hi) / 2
				step++
				c := base
				c.Method = obex.MethodPromptOnlyProbe
				c.NameOverride = makeNameOfLen(mid)
				res := runTrial(step, fmt.Sprintf("bisect %d chars", len(c.NameOverride)), "prompt_0b", 0, c)
				if res.Success {
					lo = len(c.NameOverride)
					rep.MaxFilenameChars = lo
				} else {
					hi = len(c.NameOverride)
				}
			}
			rep.LimitReached = fmt.Sprintf("Exact max filename length = %d chars (failed at %d chars)", lo, hi)
		} else if lastPass > 0 {
			rep.LimitReached = fmt.Sprintf("Passed up to %d chars without hitting limit", lastPass)
		}

	case "charset_probe":
		chars := []struct {
			label string
			ch    string
		}{
			{"?", "?"}, {"*", "*"}, {":", ":"}, {"/", "/"}, {"\\", "\\"},
			{"<", "<"}, {">", ">"}, {"|", "|"}, {"\"", "\""}, {"newline", "\n"},
			{"!", "!"}, {"@", "@"}, {"#", "#"}, {"$", "$"}, {"%", "%"},
			{"&", "&"}, {"( )", "()"}, {"[ ]", "[]"}, {"'", "'"}, {";", ";"},
			{"space", " "}, {"Hebrew א", "א"}, {"Arabic م", "م"}, {"Emoji 😀", "😀"},
		}
		for i, item := range chars {
			if ctx.Err() != nil {
				break
			}
			c := base
			c.Method = obex.MethodPromptOnlyProbe
			c.NameOverride = fmt.Sprintf("t_%s_x.txt", item.ch)
			res := runTrial(i+1, fmt.Sprintf("char %s", item.label), "prompt_0b", 0, c)
			if res.Success {
				rep.AllowedChars = append(rep.AllowedChars, item.label)
			} else {
				rep.BlockedChars[item.label] = res.Error
			}
		}
		rep.LimitReached = fmt.Sprintf("%d allowed, %d blocked", len(rep.AllowedChars), len(rep.BlockedChars))

	case "size_escalate":
		// Escalate from last saved MaxFileBytes (or 100KB) until failure
		sizes := []int{100 * 1024, 256 * 1024, 512 * 1024, 1024 * 1024, 2 * 1024 * 1024, 4 * 1024 * 1024, 8 * 1024 * 1024}
		step := 0
		for _, sz := range sizes {
			if prevProfile.MaxFileBytes > 0 && sz <= prevProfile.MaxFileBytes {
				continue
			}
			if ctx.Err() != nil {
				break
			}
			step++
			c := base
			c.ChunkSize = 8192
			c.InterChunkDelayMs = 0
			c.NameOverride = fmt.Sprintf("size_%dKB.bin", sz/1024)
			res := runTrial(step, fmt.Sprintf("%d KB (0ms)", sz/1024), "custom_bytes", sz, c)
			if res.Success {
				rep.MaxFileBytes = sz
			} else {
				rep.LimitReached = fmt.Sprintf("Stopped at %d KB: %s", sz/1024, res.Error)
				break
			}
		}
		if rep.LimitReached == "" && rep.MaxFileBytes > 0 {
			rep.LimitReached = fmt.Sprintf("Passed up to %d KB", rep.MaxFileBytes/1024)
		}

	case "speed_tuner":
		step := 0

		// Phase 1: Probe LocalMaxPacket (8K -> 16K -> 32K -> 65K) until remoteMaxPacket stops changing
		var prevMP int
		stableMPCount := 0
		for _, adv := range []int{8192, 16384, 32768, 65000} {
			if ctx.Err() != nil {
				break
			}
			step++
			c := base
			c.LocalMaxPacket = adv
			c.ChunkSize = adv
			c.InterChunkDelayMs = 0
			c.NameOverride = fmt.Sprintf("mp_%d.bin", adv)
			res := runTrial(step, fmt.Sprintf("probe LocalMaxPkt %dB", adv), "custom_bytes", 16384, c)
			if !res.Success {
				break
			}
			if res.NegotiatedMP > 0 && res.NegotiatedMP == prevMP {
				stableMPCount++
				if stableMPCount >= 1 {
					break // Phone MaxPacket is fixed (doesn't change anymore)
				}
			} else {
				prevMP = res.NegotiatedMP
				stableMPCount = 0
			}
		}

		// Phase 2: Escalate payload size at 0ms delay until speed plateaus (<3% gain for 2 steps) OR fails
		payloads := []int{64 * 1024, 128 * 1024, 256 * 1024, 512 * 1024, 1024 * 1024, 2 * 1024 * 1024, 4 * 1024 * 1024}
		bestSustained := 0.0
		plateauStreak := 0
		failedAtBytes := 0
		lastSafeBytes := 0
		chunkToUse := 16384
		if rep.NegotiatedMaxPacket > 0 {
			chunkToUse = rep.NegotiatedMaxPacket
		}

		for _, sz := range payloads {
			if ctx.Err() != nil {
				break
			}
			step++
			c := base
			c.ChunkSize = chunkToUse
			c.InterChunkDelayMs = 0
			c.NameOverride = fmt.Sprintf("spd_%dKB_0ms.bin", sz/1024)
			res := runTrial(step, fmt.Sprintf("escalate %dKB @ 0ms", sz/1024), "custom_bytes", sz, c)
			if !res.Success {
				failedAtBytes = sz
				break
			}
			lastSafeBytes = sz
			if bestSustained > 0 {
				gain := (res.ThroughputKB - bestSustained) / bestSustained
				if gain < 0.03 {
					plateauStreak++
				} else {
					plateauStreak = 0
				}
			}
			if res.ThroughputKB > bestSustained {
				bestSustained = res.ThroughputKB
			}
			if plateauStreak >= 2 {
				rep.LimitReached = fmt.Sprintf(
					"Speed plateaued at %.2f KB/s (remoteMaxPacket=%dB, 0ms stable through %dKB)",
					bestSustained, rep.NegotiatedMaxPacket, lastSafeBytes/1024,
				)
				break
			}
		}

		// Phase 3: If 0ms failed at failedAtBytes, step up delay (5 -> 10 -> 20 -> 30 -> 50ms) until it succeeds
		if failedAtBytes > 0 && ctx.Err() == nil {
			recoveredDelay := -1
			recoveredSpeed := 0.0
			for _, dl := range []int{5, 10, 20, 30, 50} {
				if ctx.Err() != nil {
					break
				}
				step++
				c := base
				c.ChunkSize = chunkToUse
				c.InterChunkDelayMs = dl
				c.NameOverride = fmt.Sprintf("rec_%dKB_%dms.bin", failedAtBytes/1024, dl)
				res := runTrial(step, fmt.Sprintf("recover %dKB @ %dms", failedAtBytes/1024, dl), "custom_bytes", failedAtBytes, c)
				if res.Success {
					recoveredDelay = dl
					recoveredSpeed = res.ThroughputKB
					break
				}
			}
			if recoveredDelay >= 0 {
				rep.LimitReached = fmt.Sprintf(
					"0ms failed at %dKB; min safe delay = %dms (%.2f KB/s, remoteMaxPacket=%dB)",
					failedAtBytes/1024, recoveredDelay, recoveredSpeed, rep.NegotiatedMaxPacket,
				)
			} else {
				rep.LimitReached = fmt.Sprintf(
					"Failed at %dKB even with 50ms delay (peak %.2f KB/s at %dKB)",
					failedAtBytes/1024, bestSustained, lastSafeBytes/1024,
				)
			}
		} else if rep.LimitReached == "" {
			rep.LimitReached = fmt.Sprintf(
				"Peak sustained speed: %.2f KB/s at %dB / 0ms (remoteMaxPacket=%dB, passed through %dKB)",
				bestSustained, chunkToUse, rep.NegotiatedMaxPacket, lastSafeBytes/1024,
			)
		}

	case "srm_probe":
		// Fixed-size (256KB) apples-to-apples speed comparison: OBEX 1.0 Stop-and-Wait vs OBEX 1.2+/1.5 SRM (0x97=0x01)
		const probeSize = 256 * 1024
		type srmTrial struct {
			name    string
			ver     byte
			maxPkt  int
			srm     bool
			outName string
		}
		trials := []srmTrial{
			{"256KB OBEX 1.0 Stop-and-Wait (baseline)", 0x10, 8192, false, "srm_base_10.bin"},
			{"256KB OBEX 1.0 + SRM (0x97=0x01)", 0x10, 8192, true, "srm_10.bin"},
			{"256KB OBEX 1.2 + SRM + 65K MaxPkt", 0x12, 65000, true, "srm_12_65k.bin"},
			{"256KB OBEX 1.5 + SRM + 65K MaxPkt", 0x15, 65000, true, "srm_15_65k.bin"},
		}
		var baseDataKB, bestSRMDataKB float64
		anySRM := false
		for i, tr := range trials {
			if ctx.Err() != nil {
				break
			}
			c := base
			c.ObexVersion = tr.ver
			c.LocalMaxPacket = tr.maxPkt
			c.ChunkSize = tr.maxPkt
			c.InterChunkDelayMs = 0
			c.EnableSRM = tr.srm
			c.NameOverride = tr.outName
			res := runTrial(i+1, tr.name, "custom_bytes", probeSize, c)
			if res.Success {
				if !tr.srm {
					baseDataKB = res.DataThroughputKB
				} else {
					if res.SRMNegotiated {
						anySRM = true
					}
					if res.DataThroughputKB > bestSRMDataKB {
						bestSRMDataKB = res.DataThroughputKB
					}
				}
			}
		}
		if anySRM {
			rep.LimitReached = fmt.Sprintf(
				"SRM SUPPORTED! Pure-data speed: baseline %.2f KB/s -> SRM %.2f KB/s (remoteMaxPacket=%dB)",
				baseDataKB, bestSRMDataKB, rep.NegotiatedMaxPacket,
			)
		} else {
			rep.LimitReached = fmt.Sprintf(
				"Phone ignored SRM (0x97=0x01) — stop-and-wait ceiling %.2f KB/s pure-data (remoteMaxPacket=%dB)",
				baseDataKB, rep.NegotiatedMaxPacket,
			)
		}

	case "crash_hunter":
		// Stop-on-crash verification battery: runs each suspect one-by-one, waits 1.5s,
		// performs a zero-file OBEX CONNECT/DISCONNECT liveness ping, and STOPS IMMEDIATELY
		// on the exact file/header that crashes or reboots the phone.
		type crashTrial struct {
			name   string
			bytes  int
			mutate func(*obex.SendConfig)
		}
		shortLen := uint32(1024)
		trials := []crashTrial{
			{"Control baseline (64KB .bin)", 64 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch1_control.bin"
			}},
			{"Normal video (256KB .mp4 + Length + video/mp4)", 256 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch2_normal_video.mp4"
				c.TypeHeader = "video/mp4"
			}},
			{"Video without Length 0xC3 (512KB .mp4)", 512 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch3_nolength_video.mp4"
				c.TypeHeader = "video/mp4"
				c.IncludeLengthHeader = false
			}},
			{"Short Length lie (0xC3=1KB, send 256KB .mp4)", 256 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch4_shortlen_video.mp4"
				c.TypeHeader = "video/mp4"
				c.LengthOverride = &shortLen
			}},
			{"Missing UTF-16BE NUL terminator (64KB .mp4)", 64 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch5_nonul_video.mp4"
				c.NameEncoding = obex.NameEncodingUTF16BENoNul
			}},
			{"Omit Name 0x01 header (16KB .mp4)", 16 * 1024, func(c *obex.SendConfig) {
				c.NameOverride = "ch6_omit_name.mp4"
				c.NameEncoding = obex.NameEncodingOmit
			}},
		}

		isLinkDropErr := func(errStr string) bool {
			low := strings.ToLower(errStr)
			// Never treat an explicit caller/user context cancellation as a phone crash
			if strings.Contains(low, "context canceled") {
				return false
			}
			for _, tok := range []string{"eof", "unreachable", "timed out", "deadline", "reset", "aborted", "broken pipe", "closed"} {
				if strings.Contains(low, tok) {
					return true
				}
			}
			return false
		}

		for i, tr := range trials {
			if ctx.Err() != nil {
				break
			}
			c := base
			c.ChunkSize = 8192
			c.InterChunkDelayMs = 0
			c.PreSendDelayMs = 0
			tr.mutate(&c)

			res := runTrial(i+1, tr.name, "custom_bytes", tr.bytes, c)
			idx := len(rep.Steps) - 1

			// If the user/HTTP client canceled the sweep, stop cleanly without flagging a phone crash
			if ctx.Err() != nil {
				rep.LimitReached = fmt.Sprintf("Sweep canceled by caller during Step #%d (%s)", i+1, tr.name)
				break
			}

			// Wait 1.5s after trial so any delayed firmware/storage crash manifests before pinging
			select {
			case <-ctx.Done():
				rep.LimitReached = fmt.Sprintf("Sweep canceled by caller after Step #%d (%s)", i+1, tr.name)
			case <-time.After(1500 * time.Millisecond):
			}
			if ctx.Err() != nil {
				break
			}

			// Zero-file OBEX CONNECT/DISCONNECT liveness ping (5s timeout, independent of HTTP client disconnect)
			pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
			alive, pingMs, pingErr := s.PingOBEX(pingCtx, normMAC)
			pingCancel()

			rep.Steps[idx].PostPingAlive = &alive
			rep.Steps[idx].PostPingMs = pingMs

			crashed := (!res.Success && isLinkDropErr(res.Error)) || !alive || pingMs > 3000
			if crashed {
				rep.Steps[idx].CrashDetected = true
				if !alive && rep.Steps[idx].Error == "" && pingErr != nil {
					rep.Steps[idx].Error = fmt.Sprintf("post-trial ping failed: %v", pingErr)
				}
				rep.CrashCulprit = fmt.Sprintf("Step #%d: %s (%s)", i+1, tr.name, c.NameOverride)
				s.LogActivity(actor, source, "crash_detected", intent, normMAC, "error",
					fmt.Sprintf("CRASH DETECTED on %s (pingAlive=%v, pingMs=%.0fms) — stopping sweep immediately!", rep.CrashCulprit, alive, pingMs))
				s.Publish("sweep_progress", rep)

				// Poll zero-file PingOBEX every 2s (up to 45s) to measure exact reboot recovery time
				if !alive && ctx.Err() == nil {
					recStart := time.Now()
					deadline := time.Now().Add(45 * time.Second)
					for time.Now().Before(deadline) && ctx.Err() == nil {
						select {
						case <-ctx.Done():
							break
						case <-time.After(2 * time.Second):
						}
						pCtx, pCancel := context.WithTimeout(context.Background(), 4*time.Second)
						back, _, _ := s.PingOBEX(pCtx, normMAC)
						pCancel()
						if back {
							rep.Steps[idx].RebootRecoveryS = float64(int(time.Since(recStart).Seconds()*10+0.5)) / 10.0
							break
						}
					}
				}

				if rep.Steps[idx].RebootRecoveryS > 0 {
					rep.LimitReached = fmt.Sprintf(
						"CRASH CONFIRMED on %s — stopped immediately; phone rebooted and recovered in %.1fs",
						rep.CrashCulprit, rep.Steps[idx].RebootRecoveryS,
					)
				} else if !alive {
					rep.LimitReached = fmt.Sprintf(
						"CRASH CONFIRMED on %s — stopped immediately; phone stayed offline >45s",
						rep.CrashCulprit,
					)
				} else {
					rep.LimitReached = fmt.Sprintf(
						"CRASH/REBOOT DETECTED on %s (link dropped / %.0fms stall, then phone came back online) — stopped immediately",
						rep.CrashCulprit, res.DurationMs,
					)
				}
				s.Publish("sweep_progress", rep)
				break // STOP IMMEDIATELY — never fire another file after a crash!
			}
			s.Publish("sweep_progress", rep)
		}
		if rep.CrashCulprit == "" && rep.LimitReached == "" {
			rep.LimitReached = fmt.Sprintf("No crash detected across %d/%d trials (all post-trial pings alive)", rep.PassedSteps, rep.TotalSteps)
		}

	case "chunk_matrix":
		step := 0
		for _, ch := range []int{1024, 4096, 8192, 16384} {
			for _, dl := range []int{0, 10, 30} {
				if ctx.Err() != nil {
					break
				}
				step++
				c := base
				c.ChunkSize = ch
				c.InterChunkDelayMs = dl
				c.NameOverride = fmt.Sprintf("sweep_%dB_%dms.bin", ch, dl)
				runTrial(step, fmt.Sprintf("%dB / %dms", ch, dl), "custom_bytes", 32768, c)
			}
		}

	case "filename_ladder":
		for i, n := range []int{16, 32, 40, 64, 96, 128} {
			if ctx.Err() != nil {
				break
			}
			c := base
			c.Method = obex.MethodPromptOnlyProbe
			c.NameOverride = makeNameOfLen(n)
			res := runTrial(i+1, fmt.Sprintf("%d-char filename", len(c.NameOverride)), "prompt_0b", 0, c)
			if res.Success && len(c.NameOverride) > rep.MaxFilenameChars {
				rep.MaxFilenameChars = len(c.NameOverride)
			}
		}

	case "quirks_probe":
		c1 := base
		c1.NameOverride = "שלום_bom.jpg"
		c1.NameEncoding = obex.NameEncodingUTF16BEBOM
		c2 := base
		c2.NameOverride = "שלום_nobom.jpg"
		c2.NameEncoding = obex.NameEncodingUTF16BENoBOM
		c3 := base
		c3.NameOverride = "no_length.txt"
		c3.IncludeLengthHeader = false
		c4 := base
		c4.NameOverride = "with_mime.jpg"
		c4.TypeHeader = "image/jpeg"
		c5 := base
		c5.Method = obex.MethodMultiFileSession
		c5.MultiFileCount = 2
		c5.NameOverride = "multi.jpg"
		trials := []struct {
			name   string
			preset string
			cfg    obex.SendConfig
		}{
			{"Hebrew UTF-16BE + BOM", "nokia_jpg", c1},
			{"Hebrew UTF-16BE NO BOM", "nokia_jpg", c2},
			{"Omit Length (0xC3)", "text_1kb", c3},
			{"With MIME Type (0x42)", "nokia_jpg", c4},
			{"Multi-File Single Session (2x)", "nokia_jpg", c5},
		}
		for i, tr := range trials {
			if ctx.Err() != nil {
				break
			}
			runTrial(i+1, tr.name, tr.preset, 0, tr.cfg)
		}

	default:
		return SweepReport{}, fmt.Errorf("unknown sweep suite %q", suite)
	}

	rep.CompletedAt = time.Now().UTC().Format(time.RFC3339)
	s.updateProfileFromSweep(rep)
	s.mu.Lock()
	s.sweeps = append([]SweepReport{rep}, s.sweeps...)
	if len(s.sweeps) > 25 {
		s.sweeps = s.sweeps[:25]
	}
	s.mu.Unlock()
	s.LogActivity(actor, source, "run_sweep", intent, normMAC, "ok",
		fmt.Sprintf("Auto-test %s finished: %d/%d passed (%s)", suite, rep.PassedSteps, rep.TotalSteps, rep.LimitReached))
	s.Publish("sweep_done", rep)
	return rep, nil
}

func (s *Studio) updateProfileFromSweep(rep SweepReport) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.profiles[rep.TargetMAC]
	p.MAC = rep.TargetMAC
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	p.SupportsOPP = p.SupportsOPP || rep.PassedSteps > 0
	if rep.NegotiatedMaxPacket > 0 {
		p.NegotiatedMaxPacket = rep.NegotiatedMaxPacket
	}
	if rep.PeakThroughputKB > p.PeakThroughputKB {
		p.PeakThroughputKB = rep.PeakThroughputKB
		p.BestChunkSize = rep.BestChunkSize
		p.BestDelayMs = rep.BestDelayMs
	}
	if rep.MaxFilenameChars > p.MaxFilenameChars {
		p.MaxFilenameChars = rep.MaxFilenameChars
	}
	if rep.MaxFileBytes > p.MaxFileBytes {
		p.MaxFileBytes = rep.MaxFileBytes
	}
	if len(rep.AllowedChars) > 0 {
		p.AllowedChars = rep.AllowedChars
	}
	if len(rep.BlockedChars) > 0 {
		if p.BlockedChars == nil {
			p.BlockedChars = map[string]string{}
		}
		for k, v := range rep.BlockedChars {
			p.BlockedChars[k] = v
		}
	}
	s.profiles[rep.TargetMAC] = p
	s.saveProfilesLocked()
	s.Publish("profiles", s.listProfilesLocked())
}

func (s *Studio) updateProfileFromReport(rep obex.TransferReport) {
	if rep.TargetMAC == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.profiles[rep.TargetMAC]
	p.MAC = rep.TargetMAC
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if rep.NegotiatedMaxPkt > 0 {
		p.NegotiatedMaxPacket = rep.NegotiatedMaxPkt
	}
	if rep.Success {
		p.SupportsOPP = true
		if rep.AvgThroughputKB > p.PeakThroughputKB {
			p.PeakThroughputKB = rep.AvgThroughputKB
			p.BestChunkSize = rep.Config.ChunkSize
			p.BestDelayMs = rep.Config.InterChunkDelayMs
		}
	}
	s.profiles[rep.TargetMAC] = p
	s.saveProfilesLocked()
}

func (s *Studio) saveProfilesLocked() {
	raw, _ := json.MarshalIndent(s.profiles, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "profiles.json"), raw, 0o644)
}

func (s *Studio) listProfilesLocked() []PhoneProfile {
	out := make([]PhoneProfile, 0, len(s.profiles))
	for _, p := range s.profiles {
		out = append(out, p)
	}
	return out
}

// PingOBEX performs a zero-file OBEX CONNECT -> DISCONNECT handshake against mac to verify
// the phone is alive and responsive (used by crash_hunter to detect phone crashes/reboots).
func (s *Studio) PingOBEX(ctx context.Context, mac string) (bool, float64, error) {
	start := time.Now()
	conn, err := s.backend.DialOPP(ctx, mac, 0)
	if err != nil {
		return false, float64(time.Since(start).Milliseconds()), err
	}
	defer conn.Close()
	_, _, err = obex.Ping(conn)
	totalMs := float64(int(float64(time.Since(start).Microseconds())/10.0+0.5)) / 100.0
	if err != nil {
		return false, totalMs, err
	}
	return true, totalMs, nil
}

