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
	MAC                 string  `json:"mac"`
	Name                string  `json:"name"`
	UpdatedAt           string  `json:"updated_at"`
	SupportsOPP         bool    `json:"supports_opp"`
	OPPChannel          int     `json:"opp_channel,omitempty"`
	NegotiatedMaxPacket int     `json:"negotiated_max_packet,omitempty"`
	BestChunkSize       int     `json:"best_chunk_size,omitempty"`
	BestDelayMs         int     `json:"best_delay_ms,omitempty"`
	PeakThroughputKB    float64 `json:"peak_throughput_kbps,omitempty"`
	MaxFilenameChars    int     `json:"max_filename_chars,omitempty"`
	NeedsUTF16BOM       *bool   `json:"needs_utf16_bom,omitempty"`
	NeedsLengthHeader   *bool   `json:"needs_length_header,omitempty"`
	SupportsMultiFile   *bool   `json:"supports_multi_file,omitempty"`
	Notes               string  `json:"notes,omitempty"`
}

// SweepStepResult is one trial inside a Limit-Finder Sweep.
type SweepStepResult struct {
	Step         int     `json:"step"`
	Name         string  `json:"name"`
	Success      bool    `json:"success"`
	Error        string  `json:"error,omitempty"`
	DurationMs   float64 `json:"duration_ms"`
	ThroughputKB float64 `json:"throughput_kbps"`
	NegotiatedMP int     `json:"negotiated_max_packet"`
	ChunkSize    int     `json:"chunk_size"`
	DelayMs      int     `json:"delay_ms"`
	FileNameSent string  `json:"file_name_sent"`
}

// SweepReport summarizes a full automated limit-finder sweep.
type SweepReport struct {
	ID               string            `json:"id"`
	Suite            string            `json:"suite"` // "chunk_matrix" | "filename_ladder" | "quirks_probe"
	TargetMAC        string            `json:"target_mac"`
	StartedAt        string            `json:"started_at"`
	CompletedAt      string            `json:"completed_at"`
	TotalSteps       int               `json:"total_steps"`
	PassedSteps      int               `json:"passed_steps"`
	PeakThroughputKB float64           `json:"peak_throughput_kbps"`
	BestChunkSize    int               `json:"best_chunk_size,omitempty"`
	BestDelayMs      int               `json:"best_delay_ms,omitempty"`
	MaxFilenameChars int               `json:"max_filename_chars,omitempty"`
	Steps            []SweepStepResult `json:"steps"`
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

// RunSweep executes an automated limit-finder sweep and updates the phone's saved profile.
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

	type trial struct {
		name   string
		preset string
		bytes  int
		cfg    obex.SendConfig
	}
	base := obex.DefaultSendConfig()
	base.PreSendDelayMs = 800

	var trials []trial
	switch suite {
	case "chunk_matrix":
		for _, ch := range []int{1024, 4096, 8192, 16384} {
			for _, dl := range []int{0, 10, 30} {
				c := base
				c.ChunkSize = ch
				c.InterChunkDelayMs = dl
				c.NameOverride = fmt.Sprintf("sweep_%dB_%dms.bin", ch, dl)
				trials = append(trials, trial{
					name:   fmt.Sprintf("%dB / %dms", ch, dl),
					preset: "custom_bytes",
					bytes:  32768,
					cfg:    c,
				})
			}
		}
	case "filename_ladder":
		for _, n := range []int{16, 32, 40, 64, 96, 128} {
			c := base
			c.Method = obex.MethodPromptOnlyProbe
			prefix := fmt.Sprintf("len%03d_", n)
			pad := n - len(prefix) - 4
			if pad < 1 {
				pad = 1
			}
			c.NameOverride = prefix + strings.Repeat("a", pad) + ".txt"
			trials = append(trials, trial{
				name:   fmt.Sprintf("%d-char filename", len(c.NameOverride)),
				preset: "prompt_0b",
				cfg:    c,
			})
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
		trials = []trial{
			{name: "Hebrew UTF-16BE + BOM", preset: "nokia_jpg", cfg: c1},
			{name: "Hebrew UTF-16BE NO BOM", preset: "nokia_jpg", cfg: c2},
			{name: "Omit Length (0xC3)", preset: "text_1kb", cfg: c3},
			{name: "With MIME Type (0x42)", preset: "nokia_jpg", cfg: c4},
			{name: "Multi-File Single Session (2x)", preset: "nokia_jpg", cfg: c5},
		}
	default:
		return SweepReport{}, fmt.Errorf("unknown sweep suite %q (expected chunk_matrix, filename_ladder, or quirks_probe)", suite)
	}

	rep := SweepReport{
		ID:         fmt.Sprintf("sweep-%d", time.Now().UnixMilli()),
		Suite:      suite,
		TargetMAC:  normMAC,
		StartedAt:  time.Now().UTC().Format(time.RFC3339),
		TotalSteps: len(trials),
		Steps:      make([]SweepStepResult, 0, len(trials)),
	}

	s.LogActivity(actor, source, "run_sweep", intent, normMAC, "running", fmt.Sprintf("Running %s sweep (%d steps)...", suite, len(trials)))
	s.Publish("sweep_progress", rep)

	for i, tr := range trials {
		select {
		case <-ctx.Done():
			break
		default:
		}
		exp, err := s.RunSend(ctx, SendRequest{
			TargetMAC:       normMAC,
			SyntheticPreset: tr.preset,
			SyntheticBytes:  tr.bytes,
			Config:          &tr.cfg,
			Label:           fmt.Sprintf("Sweep %s [%d/%d]: %s", suite, i+1, len(trials), tr.name),
			Actor:           actor,
			Source:          source,
			Intent:          fmt.Sprintf("Sweep %s step %d/%d (%s)", suite, i+1, len(trials), tr.name),
		})
		step := SweepStepResult{
			Step:         i + 1,
			Name:         tr.name,
			ChunkSize:    tr.cfg.ChunkSize,
			DelayMs:      tr.cfg.InterChunkDelayMs,
			FileNameSent: tr.cfg.NameOverride,
		}
		if err != nil {
			step.Error = err.Error()
		} else {
			step.Success = exp.Report.Success
			step.Error = exp.Report.Error
			step.DurationMs = exp.Report.TotalDurationMs
			step.ThroughputKB = exp.Report.AvgThroughputKB
			step.NegotiatedMP = exp.Report.NegotiatedMaxPkt
			if step.Success {
				rep.PassedSteps++
				if step.ThroughputKB > rep.PeakThroughputKB {
					rep.PeakThroughputKB = step.ThroughputKB
					rep.BestChunkSize = step.ChunkSize
					rep.BestDelayMs = step.DelayMs
				}
				if suite == "filename_ladder" && len(step.FileNameSent) > rep.MaxFilenameChars {
					rep.MaxFilenameChars = len(step.FileNameSent)
				}
			}
		}
		rep.Steps = append(rep.Steps, step)
		s.Publish("sweep_progress", rep)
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
		fmt.Sprintf("Sweep %s finished: %d/%d passed (peak %.1f KB/s)", suite, rep.PassedSteps, rep.TotalSteps, rep.PeakThroughputKB))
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
	if rep.PeakThroughputKB > p.PeakThroughputKB {
		p.PeakThroughputKB = rep.PeakThroughputKB
		p.BestChunkSize = rep.BestChunkSize
		p.BestDelayMs = rep.BestDelayMs
	}
	if rep.MaxFilenameChars > p.MaxFilenameChars {
		p.MaxFilenameChars = rep.MaxFilenameChars
	}
	for _, st := range rep.Steps {
		if st.NegotiatedMP > 0 {
			p.NegotiatedMaxPacket = st.NegotiatedMP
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
