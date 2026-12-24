package studio

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/obex"
)

const randomAlnumChars = "abcdefghijklmnopqrstuvwxyz0123456789"

// SavedSendConfig stores a complete, reusable OBEX send preset with all transfer parameters.
type SavedSendConfig struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Description     string          `json:"description,omitempty"`
	TargetMAC       string          `json:"target_mac,omitempty"`
	SyntheticPreset string          `json:"synthetic_preset,omitempty"`
	SyntheticBytes  int             `json:"synthetic_bytes,omitempty"`
	FilePath        string          `json:"file_path,omitempty"`
	FileName        string          `json:"file_name,omitempty"`
	ContentBase64   string          `json:"content_base64,omitempty"`
	RandomName      bool            `json:"random_name"`
	RandomNameLen   int             `json:"random_name_len,omitempty"`
	ExtensionMode   string          `json:"extension_mode,omitempty"` // "omit" | "auto" | "custom"
	CustomExtension string          `json:"custom_extension,omitempty"`
	Config          obex.SendConfig `json:"config"`
	CreatedAt       string          `json:"created_at"`
	UpdatedAt       string          `json:"updated_at"`
}

// ScheduleBatchItem defines one saved configuration and how many times to send it per batch run.
type ScheduleBatchItem struct {
	SavedConfigID string `json:"saved_config_id"`
	Count         int    `json:"count"`
}

// ScheduleJob defines a recurring or one-shot custom batch send schedule.
type ScheduleJob struct {
	ID                  string              `json:"id"`
	Name                string              `json:"name"`
	TargetMAC           string              `json:"target_mac,omitempty"`
	Items               []ScheduleBatchItem `json:"items"`
	IntervalSeconds     int                 `json:"interval_seconds"`
	DelayBetweenItemsMs int                 `json:"delay_between_items_ms"`
	MaxRuns             int                 `json:"max_runs"` // 0 = unlimited until stopped
	StopOnError         bool                `json:"stop_on_error"`
	Enabled             bool                `json:"enabled"`
	Running             bool                `json:"running"`
	RunsCompleted       int                 `json:"runs_completed"`
	TotalSent           int                 `json:"total_sent"`
	TotalFailed         int                 `json:"total_failed"`
	LastRunAt           string              `json:"last_run_at,omitempty"`
	NextRunAt           string              `json:"next_run_at,omitempty"`
	LastStatus          string              `json:"last_status,omitempty"`
	LastError           string              `json:"last_error,omitempty"`
	CreatedAt           string              `json:"created_at"`
	UpdatedAt           string              `json:"updated_at"`
}

// GenerateUniqueRandomName creates a guaranteed-unique random alphanumeric name (a-z, 0-9)
// without forcing an extension unless requested via extMode ("omit" | "auto" | "custom").
func (s *Studio) GenerateUniqueRandomName(length int, extMode, customExt, baseName string) string {
	if length < 4 {
		length = 8
	}
	if length > 32 {
		length = 32
	}

	s.mu.Lock()
	if s.usedRandomNames == nil {
		s.usedRandomNames = map[string]struct{}{}
	}
	if len(s.usedRandomNames) > 50000 {
		s.usedRandomNames = map[string]struct{}{}
	}

	var stem string
	maxIdx := big.NewInt(int64(len(randomAlnumChars)))
	for attempt := 0; attempt < 64; attempt++ {
		var b strings.Builder
		b.Grow(length)
		for i := 0; i < length; i++ {
			n, err := rand.Int(rand.Reader, maxIdx)
			if err != nil {
				b.WriteByte(randomAlnumChars[(time.Now().UnixNano()+int64(i))%int64(len(randomAlnumChars))])
			} else {
				b.WriteByte(randomAlnumChars[n.Int64()])
			}
		}
		cand := b.String()
		if _, exists := s.usedRandomNames[cand]; !exists {
			s.usedRandomNames[cand] = struct{}{}
			stem = cand
			break
		}
	}
	s.mu.Unlock()

	if stem == "" {
		stem = fmt.Sprintf("r%x", time.Now().UnixNano())
	}

	ext := ""
	switch strings.ToLower(strings.TrimSpace(extMode)) {
	case "custom":
		cleaned := sanitizeExt(customExt)
		if cleaned != "" {
			ext = "." + cleaned
		}
	case "auto":
		if dot := strings.LastIndex(baseName, "."); dot > 0 && dot < len(baseName)-1 {
			cleaned := sanitizeExt(baseName[dot+1:])
			if cleaned != "" {
				ext = "." + cleaned
			}
		}
	default: // "omit" or empty -> pure random name without extension
		ext = ""
	}

	return stem + ext
}

func sanitizeExt(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, ".")
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ListSavedConfigs returns all persisted saved send configurations.
func (s *Studio) ListSavedConfigs() []SavedSendConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return nonNilCopy(s.savedConfigs)
}

// UpsertSavedConfig creates or updates a saved send configuration.
func (s *Studio) UpsertSavedConfig(sc SavedSendConfig, actor, source, intent string) (SavedSendConfig, error) {
	if err := s.CheckAgentAllowed(actor, source, "save_send_config", intent); err != nil {
		return SavedSendConfig{}, err
	}
	sc.Name = strings.TrimSpace(sc.Name)
	if sc.Name == "" {
		return SavedSendConfig{}, fmt.Errorf("configuration name is required")
	}
	sc.Config = sc.Config.Normalize()
	if sc.RandomNameLen <= 0 {
		sc.RandomNameLen = 8
	}
	if sc.ExtensionMode == "" {
		sc.ExtensionMode = "omit"
	}
	now := time.Now().UTC().Format(time.RFC3339)

	s.mu.Lock()
	updated := false
	if sc.ID != "" {
		for i := range s.savedConfigs {
			if s.savedConfigs[i].ID == sc.ID {
				sc.CreatedAt = s.savedConfigs[i].CreatedAt
				sc.UpdatedAt = now
				s.savedConfigs[i] = sc
				updated = true
				break
			}
		}
	}
	if !updated {
		if sc.ID == "" {
			sc.ID = fmt.Sprintf("cfg-%d", time.Now().UnixMilli())
		}
		sc.CreatedAt = now
		sc.UpdatedAt = now
		s.savedConfigs = append(s.savedConfigs, sc)
	}
	s.saveSavedConfigsLocked()
	list := nonNilCopy(s.savedConfigs)
	s.mu.Unlock()

	s.LogActivity(actor, source, "save_send_config", intent, sc.TargetMAC, "ok", fmt.Sprintf("Saved send config %q (%s)", sc.Name, sc.ID))
	s.Publish("saved_configs", list)
	return sc, nil
}

// DeleteSavedConfig removes a saved send configuration by ID.
func (s *Studio) DeleteSavedConfig(id, actor, source, intent string) error {
	if err := s.CheckAgentAllowed(actor, source, "delete_send_config", intent); err != nil {
		return err
	}
	s.mu.Lock()
	out := make([]SavedSendConfig, 0, len(s.savedConfigs))
	found := false
	for _, sc := range s.savedConfigs {
		if sc.ID == id {
			found = true
			continue
		}
		out = append(out, sc)
	}
	if !found {
		s.mu.Unlock()
		return fmt.Errorf("saved config %q not found", id)
	}
	s.savedConfigs = out
	s.saveSavedConfigsLocked()
	list := nonNilCopy(s.savedConfigs)
	s.mu.Unlock()

	s.LogActivity(actor, source, "delete_send_config", intent, "", "ok", fmt.Sprintf("Deleted saved config %s", id))
	s.Publish("saved_configs", list)
	return nil
}

// RunSavedConfig executes a saved send configuration immediately, generating a unique random name if enabled.
func (s *Studio) RunSavedConfig(ctx context.Context, id, targetMACOverride, actor, source, intent string) (ExperimentRecord, error) {
	s.mu.RLock()
	var sc *SavedSendConfig
	for i := range s.savedConfigs {
		if s.savedConfigs[i].ID == id {
			cp := s.savedConfigs[i]
			sc = &cp
			break
		}
	}
	s.mu.RUnlock()
	if sc == nil {
		return ExperimentRecord{}, fmt.Errorf("saved config %q not found", id)
	}

	mac := strings.TrimSpace(targetMACOverride)
	if mac == "" {
		mac = strings.TrimSpace(sc.TargetMAC)
	}
	if mac == "" {
		return ExperimentRecord{}, fmt.Errorf("target_mac is required to run saved config %q", sc.Name)
	}

	cfg := sc.Config.Normalize()
	if sc.RandomName {
		baseName := sc.FileName
		if baseName == "" && sc.FilePath != "" {
			baseName = filepath.Base(sc.FilePath)
		}
		if baseName == "" {
			switch sc.SyntheticPreset {
			case "nokia_jpg":
				baseName = "nokia_240x320.jpg"
			case "text_1kb":
				baseName = "test_1kb.txt"
			case "prompt_0b":
				baseName = "Hello Nokia"
			default:
				if sc.SyntheticPreset != "" {
					baseName = sc.SyntheticPreset + ".bin"
				}
			}
		}
		cfg.NameOverride = s.GenerateUniqueRandomName(sc.RandomNameLen, sc.ExtensionMode, sc.CustomExtension, baseName)
	}

	req := SendRequest{
		TargetMAC:       mac,
		FilePath:        sc.FilePath,
		FileName:        sc.FileName,
		ContentBase64:   sc.ContentBase64,
		SyntheticPreset: sc.SyntheticPreset,
		SyntheticBytes:  sc.SyntheticBytes,
		Config:          &cfg,
		Label:           fmt.Sprintf("Saved: %s", sc.Name),
		Actor:           actor,
		Source:          source,
		Intent:          intent,
	}
	if req.Intent == "" {
		req.Intent = fmt.Sprintf("Run saved config %q", sc.Name)
	}
	return s.RunSend(ctx, req)
}

// ListSchedules returns all configured scheduled batch jobs.
func (s *Studio) ListSchedules() []ScheduleJob {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return nonNilCopy(s.schedules)
}

// UpsertSchedule creates or updates a scheduled batch job.
func (s *Studio) UpsertSchedule(job ScheduleJob, actor, source, intent string) (ScheduleJob, error) {
	if err := s.CheckAgentAllowed(actor, source, "save_schedule", intent); err != nil {
		return ScheduleJob{}, err
	}
	job.Name = strings.TrimSpace(job.Name)
	if job.Name == "" {
		return ScheduleJob{}, fmt.Errorf("schedule name is required")
	}
	if len(job.Items) == 0 {
		return ScheduleJob{}, fmt.Errorf("schedule must include at least one batch item")
	}
	for i := range job.Items {
		if job.Items[i].Count <= 0 {
			job.Items[i].Count = 1
		}
	}
	if job.IntervalSeconds < 5 {
		job.IntervalSeconds = 5
	}
	if job.DelayBetweenItemsMs < 0 {
		job.DelayBetweenItemsMs = 0
	}
	if job.MaxRuns < 0 {
		job.MaxRuns = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)

	s.mu.Lock()
	updated := false
	if job.ID != "" {
		for i := range s.schedules {
			if s.schedules[i].ID == job.ID {
				// Preserve runtime counters and running state
				job.CreatedAt = s.schedules[i].CreatedAt
				job.UpdatedAt = now
				job.Running = s.schedules[i].Running
				job.RunsCompleted = s.schedules[i].RunsCompleted
				job.TotalSent = s.schedules[i].TotalSent
				job.TotalFailed = s.schedules[i].TotalFailed
				job.LastRunAt = s.schedules[i].LastRunAt
				job.NextRunAt = s.schedules[i].NextRunAt
				job.LastStatus = s.schedules[i].LastStatus
				job.LastError = s.schedules[i].LastError
				s.schedules[i] = job
				updated = true
				break
			}
		}
	}
	if !updated {
		if job.ID == "" {
			job.ID = fmt.Sprintf("sched-%d", time.Now().UnixMilli())
		}
		job.CreatedAt = now
		job.UpdatedAt = now
		job.Running = false
		s.schedules = append(s.schedules, job)
	}
	s.saveSchedulesLocked()
	list := nonNilCopy(s.schedules)
	s.mu.Unlock()

	s.LogActivity(actor, source, "save_schedule", intent, job.TargetMAC, "ok", fmt.Sprintf("Saved schedule %q (%d item(s), every %ds)", job.Name, len(job.Items), job.IntervalSeconds))
	s.Publish("schedules", list)
	return job, nil
}

// DeleteSchedule stops (if running) and deletes a schedule by ID.
func (s *Studio) DeleteSchedule(id, actor, source, intent string) error {
	if err := s.CheckAgentAllowed(actor, source, "delete_schedule", intent); err != nil {
		return err
	}
	s.mu.Lock()
	if cancel, ok := s.schedCancels[id]; ok {
		cancel()
		delete(s.schedCancels, id)
	}
	out := make([]ScheduleJob, 0, len(s.schedules))
	found := false
	for _, j := range s.schedules {
		if j.ID == id {
			found = true
			continue
		}
		out = append(out, j)
	}
	if !found {
		s.mu.Unlock()
		return fmt.Errorf("schedule %q not found", id)
	}
	s.schedules = out
	s.saveSchedulesLocked()
	list := nonNilCopy(s.schedules)
	s.mu.Unlock()

	s.LogActivity(actor, source, "delete_schedule", intent, "", "ok", fmt.Sprintf("Deleted schedule %s", id))
	s.Publish("schedules", list)
	return nil
}

// StartSchedule launches the background interval loop for a schedule job.
func (s *Studio) StartSchedule(id, actor, source, intent string) (ScheduleJob, error) {
	if err := s.CheckAgentAllowed(actor, source, "start_schedule", intent); err != nil {
		return ScheduleJob{}, err
	}
	s.mu.Lock()
	idx := -1
	for i := range s.schedules {
		if s.schedules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return ScheduleJob{}, fmt.Errorf("schedule %q not found", id)
	}
	if s.schedCancels == nil {
		s.schedCancels = map[string]context.CancelFunc{}
	}
	if cancel, ok := s.schedCancels[id]; ok {
		cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.schedCancels[id] = cancel
	s.schedules[idx].Enabled = true
	s.schedules[idx].Running = true
	s.schedules[idx].LastStatus = "running"
	s.schedules[idx].LastError = ""
	s.schedules[idx].NextRunAt = time.Now().UTC().Format(time.RFC3339)
	job := s.schedules[idx]
	s.saveSchedulesLocked()
	list := nonNilCopy(s.schedules)
	s.mu.Unlock()

	s.LogActivity(actor, source, "start_schedule", intent, job.TargetMAC, "ok", fmt.Sprintf("Started schedule %q (every %ds)", job.Name, job.IntervalSeconds))
	s.Publish("schedules", list)

	go s.runScheduleLoop(ctx, id, actor, source)
	return job, nil
}

// StopSchedule pauses/stops a running schedule job.
func (s *Studio) StopSchedule(id, actor, source, intent string) (ScheduleJob, error) {
	if err := s.CheckAgentAllowed(actor, source, "stop_schedule", intent); err != nil {
		return ScheduleJob{}, err
	}
	s.mu.Lock()
	idx := -1
	for i := range s.schedules {
		if s.schedules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return ScheduleJob{}, fmt.Errorf("schedule %q not found", id)
	}
	if cancel, ok := s.schedCancels[id]; ok {
		cancel()
		delete(s.schedCancels, id)
	}
	s.schedules[idx].Enabled = false
	s.schedules[idx].Running = false
	s.schedules[idx].NextRunAt = ""
	s.schedules[idx].LastStatus = "stopped"
	job := s.schedules[idx]
	s.saveSchedulesLocked()
	list := nonNilCopy(s.schedules)
	s.mu.Unlock()

	s.LogActivity(actor, source, "stop_schedule", intent, job.TargetMAC, "ok", fmt.Sprintf("Stopped schedule %q", job.Name))
	s.Publish("schedules", list)
	return job, nil
}

// RunScheduleNow executes a single batch run of the schedule immediately.
func (s *Studio) RunScheduleNow(ctx context.Context, id, actor, source, intent string) (ScheduleJob, error) {
	if err := s.CheckAgentAllowed(actor, source, "run_schedule_now", intent); err != nil {
		return ScheduleJob{}, err
	}
	return s.executeScheduleBatch(ctx, id, actor, source)
}

func (s *Studio) runScheduleLoop(ctx context.Context, id, actor, source string) {
	for {
		if ctx.Err() != nil {
			return
		}
		job, err := s.executeScheduleBatch(ctx, id, actor, source)
		if err != nil {
			return
		}

		// Check max_runs or stop_on_error
		shouldStop := false
		if job.MaxRuns > 0 && job.RunsCompleted >= job.MaxRuns {
			shouldStop = true
		}
		if job.StopOnError && job.LastError != "" {
			shouldStop = true
		}
		if shouldStop {
			s.mu.Lock()
			for i := range s.schedules {
				if s.schedules[i].ID == id {
					s.schedules[i].Running = false
					s.schedules[i].Enabled = false
					s.schedules[i].NextRunAt = ""
					if s.schedules[i].MaxRuns > 0 && s.schedules[i].RunsCompleted >= s.schedules[i].MaxRuns {
						s.schedules[i].LastStatus = "completed"
					} else {
						s.schedules[i].LastStatus = "stopped_on_error"
					}
					break
				}
			}
			delete(s.schedCancels, id)
			s.saveSchedulesLocked()
			list := nonNilCopy(s.schedules)
			s.mu.Unlock()
			s.Publish("schedules", list)
			return
		}

		waitDur := time.Duration(job.IntervalSeconds) * time.Second
		nextAt := time.Now().Add(waitDur).UTC().Format(time.RFC3339)
		s.mu.Lock()
		for i := range s.schedules {
			if s.schedules[i].ID == id {
				s.schedules[i].NextRunAt = nextAt
				break
			}
		}
		list := nonNilCopy(s.schedules)
		s.mu.Unlock()
		s.Publish("schedules", list)

		select {
		case <-ctx.Done():
			return
		case <-time.After(waitDur):
		}
	}
}

func (s *Studio) executeScheduleBatch(ctx context.Context, id, actor, source string) (ScheduleJob, error) {
	s.mu.RLock()
	var job *ScheduleJob
	for i := range s.schedules {
		if s.schedules[i].ID == id {
			cp := s.schedules[i]
			job = &cp
			break
		}
	}
	s.mu.RUnlock()
	if job == nil {
		return ScheduleJob{}, fmt.Errorf("schedule %q not found", id)
	}

	sent := 0
	failed := 0
	var lastErr string

	for _, item := range job.Items {
		count := item.Count
		if count <= 0 {
			count = 1
		}
		for c := 0; c < count; c++ {
			if ctx.Err() != nil {
				break
			}
			intent := fmt.Sprintf("Scheduled batch %q (run #%d, item %s %d/%d)", job.Name, job.RunsCompleted+1, item.SavedConfigID, c+1, count)
			exp, err := s.RunSavedConfig(ctx, item.SavedConfigID, job.TargetMAC, actor, source, intent)
			if err != nil {
				failed++
				lastErr = err.Error()
				if job.StopOnError {
					break
				}
			} else if !exp.Report.Success {
				failed++
				lastErr = exp.Report.Error
				if job.StopOnError {
					break
				}
			} else {
				sent++
			}
			if job.DelayBetweenItemsMs > 0 && ctx.Err() == nil {
				select {
				case <-ctx.Done():
				case <-time.After(time.Duration(job.DelayBetweenItemsMs) * time.Millisecond):
				}
			}
		}
		if (job.StopOnError && failed > 0) || ctx.Err() != nil {
			break
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	var updated JobCopy
	_ = updated
	var ret ScheduleJob
	for i := range s.schedules {
		if s.schedules[i].ID == id {
			s.schedules[i].RunsCompleted++
			s.schedules[i].TotalSent += sent
			s.schedules[i].TotalFailed += failed
			s.schedules[i].LastRunAt = now
			s.schedules[i].LastError = lastErr
			if failed == 0 {
				s.schedules[i].LastStatus = fmt.Sprintf("ok (%d sent)", sent)
			} else {
				s.schedules[i].LastStatus = fmt.Sprintf("partial/err (%d sent, %d failed)", sent, failed)
			}
			ret = s.schedules[i]
			break
		}
	}
	s.saveSchedulesLocked()
	list := nonNilCopy(s.schedules)
	s.mu.Unlock()

	s.Publish("schedules", list)
	return ret, nil
}

type JobCopy struct{}

func (s *Studio) saveSavedConfigsLocked() {
	raw, _ := json.MarshalIndent(s.savedConfigs, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "saved_configs.json"), raw, 0o644)
}

func (s *Studio) saveSchedulesLocked() {
	raw, _ := json.MarshalIndent(s.schedules, "", "  ")
	_ = os.WriteFile(filepath.Join(s.dataDir, "schedules.json"), raw, 0o644)
}
