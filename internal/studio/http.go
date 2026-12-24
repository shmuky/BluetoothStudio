package studio

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/shmuky/BluetoothStudio/internal/bluetooth"
	"github.com/shmuky/BluetoothStudio/internal/obex"
)

func decodeBase64(s string) ([]byte, error) {
	if idx := strings.Index(s, ","); idx >= 0 && strings.HasPrefix(s, "data:") {
		s = s[idx+1:]
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(s))
}

// NewHTTPHandler builds the local loopback REST + SSE + embedded web UI router.
func (s *Studio) NewHTTPHandler(uiFS fs.FS) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]interface{}{
			"ok":      true,
			"app":     "bluetooth-studio",
			"backend": s.backend.Name(),
		})
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.Snapshot(r.Context()))
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch := s.Subscribe()
		defer s.Unsubscribe(ch)

		// Send initial hello ping
		fmt.Fprintf(w, "event: ready\ndata: {\"ok\":true}\n\n")
		flusher.Flush()

		for {
			select {
			case <-r.Context().Done():
				return
			case ev, open := <-ch:
				if !open {
					return
				}
				raw, _ := json.Marshal(ev)
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, raw)
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.mu.RLock()
			cfg := s.config
			s.mu.RUnlock()
			writeJSON(w, 200, cfg)
		case http.MethodPut, http.MethodPost:
			var cfg obex.SendConfig
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeErr(w, 400, err)
				return
			}
			actor, source, intent := actorMeta(r)
			updated, err := s.UpdateConfig(cfg, actor, source, intent)
			if err != nil {
				writeErr(w, 403, err)
				return
			}
			writeJSON(w, 200, updated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/config/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		if intent == "" {
			intent = "Reset OBEX settings to btserver defaults"
		}
		cfg, err := s.ResetDefaults(actor, source, intent)
		if err != nil {
			writeErr(w, 403, err)
			return
		}
		writeJSON(w, 200, cfg)
	})

	mux.HandleFunc("/api/agent-lock", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Locked bool `json:"locked"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		s.SetAgentLocked(body.Locked)
		writeJSON(w, 200, map[string]bool{"agent_locked": body.Locked})
	})

	mux.HandleFunc("/api/adapter/name", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		info, err := s.SetPresentedName(r.Context(), body.Name, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/adapter/mode", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Connectable  bool `json:"connectable"`
			Discoverable bool `json:"discoverable"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		info, err := s.SetRadioMode(r.Context(), body.Connectable, body.Discoverable, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/adapter/recover", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		msg, err := s.RecoverRadio(r.Context(), actor, source, intent)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]string{"message": msg})
	})

	mux.HandleFunc("/api/devices/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			DurationSec int `json:"duration_sec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		actor, source, intent := actorMeta(r)
		devs, err := s.Scan(r.Context(), body.DurationSec, actor, source, intent)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, devs)
	})

	mux.HandleFunc("/api/devices/paired", func(w http.ResponseWriter, r *http.Request) {
		devs, err := s.backend.ListPaired(r.Context())
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, devs)
	})

	mux.HandleFunc("/api/devices/pair", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var opts bluetooth.PairOptions
		if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		res, err := s.Pair(r.Context(), opts, actor, source, intent)
		if err != nil {
			writeJSON(w, 400, map[string]interface{}{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/devices/unpair", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Address string `json:"address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		if err := s.Unpair(r.Context(), body.Address, actor, source, intent); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/devices/probe-opp", func(w http.ResponseWriter, r *http.Request) {
		mac := r.URL.Query().Get("mac")
		ch, err := s.ProbeOPP(r.Context(), mac)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"mac": mac, "opp_channel": ch, "supports_opp": true})
	})

	mux.HandleFunc("/api/devices/link-key", func(w http.ResponseWriter, r *http.Request) {
		mac := r.URL.Query().Get("mac")
		info, err := s.InspectLinkKey(r.Context(), mac)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, info)
	})

	mux.HandleFunc("/api/autopair/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Code    string `json:"code"`
			PIN     string `json:"pin"`
			Minutes int    `json:"minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		st, err := s.StartAutoPair(body.Code, body.PIN, body.Minutes, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, st)
	})

	mux.HandleFunc("/api/autopair/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		s.StopAutoPair()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/transfer/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req SendRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		if req.Actor == "" {
			req.Actor = actor
		}
		if req.Source == "" {
			req.Source = source
		}
		if req.Intent == "" {
			req.Intent = intent
		}
		rec, err := s.RunSend(r.Context(), req)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, rec)
	})

	mux.HandleFunc("/api/transfer/abort", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, _ := actorMeta(r)
		aborted := s.AbortActive(actor, source)
		writeJSON(w, 200, map[string]bool{"aborted": aborted})
	})

	mux.HandleFunc("/api/receiver/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		if err := s.StartReceiver(actor, source, intent); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"running": true})
	})

	mux.HandleFunc("/api/receiver/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		_ = s.StopReceiver(actor, source, intent)
		writeJSON(w, 200, map[string]bool{"running": false})
	})

	mux.HandleFunc("/api/prefs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			s.mu.RLock()
			p := s.prefs
			s.mu.RUnlock()
			writeJSON(w, 200, p)
		case http.MethodPut, http.MethodPost:
			var p StudioPrefs
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				writeErr(w, 400, err)
				return
			}
			actor, source, intent := actorMeta(r)
			updated, err := s.UpdatePrefs(p, actor, source, intent)
			if err != nil {
				writeErr(w, 403, err)
				return
			}
			writeJSON(w, 200, updated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/radio/wake", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		woke, msg, err := s.EnsureRadioAwake(r.Context(), actor, source, intent, true)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		info, _ := s.backend.GetAdapterInfo(r.Context())
		writeJSON(w, 200, map[string]interface{}{"woke": woke, "message": msg, "adapter": info})
	})

	mux.HandleFunc("/api/radar/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			IntervalSec int `json:"interval_sec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		actor, source, intent := actorMeta(r)
		st, err := s.StartRadar(body.IntervalSec, actor, source, intent)
		if err != nil {
			writeErr(w, 403, err)
			return
		}
		writeJSON(w, 200, st)
	})

	mux.HandleFunc("/api/radar/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		st := s.StopRadar(actor, source, intent)
		writeJSON(w, 200, st)
	})

	mux.HandleFunc("/api/radar/auto-find", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		res, err := s.AutoFindPhone(r.Context(), actor, source, intent)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/sweep/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			TargetMAC string `json:"target_mac"`
			Suite     string `json:"suite"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		rep, err := s.RunSweep(r.Context(), body.TargetMAC, body.Suite, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, rep)
	})

	mux.HandleFunc("/api/update/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.CheckUpdate(r.Context()))
	})

	mux.HandleFunc("/api/update/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		actor, source, intent := actorMeta(r)
		res, err := s.ApplyUpdate(r.Context(), actor, source, intent)
		if err != nil {
			writeJSON(w, 500, map[string]interface{}{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, 200, res)
	})

	mux.HandleFunc("/api/saved-configs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, s.ListSavedConfigs())
		case http.MethodPost, http.MethodPut:
			var sc SavedSendConfig
			if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
				writeErr(w, 400, err)
				return
			}
			actor, source, intent := actorMeta(r)
			saved, err := s.UpsertSavedConfig(sc, actor, source, intent)
			if err != nil {
				writeErr(w, 400, err)
				return
			}
			writeJSON(w, 200, saved)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/saved-configs/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		if err := s.DeleteSavedConfig(body.ID, actor, source, intent); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"deleted": true})
	})

	mux.HandleFunc("/api/saved-configs/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID        string `json:"id"`
			TargetMAC string `json:"target_mac"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		exp, err := s.RunSavedConfig(r.Context(), body.ID, body.TargetMAC, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, exp)
	})

	mux.HandleFunc("/api/schedules", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, s.ListSchedules())
		case http.MethodPost, http.MethodPut:
			var job ScheduleJob
			if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
				writeErr(w, 400, err)
				return
			}
			actor, source, intent := actorMeta(r)
			saved, err := s.UpsertSchedule(job, actor, source, intent)
			if err != nil {
				writeErr(w, 400, err)
				return
			}
			writeJSON(w, 200, saved)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/schedules/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		if err := s.DeleteSchedule(body.ID, actor, source, intent); err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"deleted": true})
	})

	mux.HandleFunc("/api/schedules/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		job, err := s.StartSchedule(body.ID, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, job)
	})

	mux.HandleFunc("/api/schedules/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		job, err := s.StopSchedule(body.ID, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, job)
	})

	mux.HandleFunc("/api/schedules/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, 400, err)
			return
		}
		actor, source, intent := actorMeta(r)
		job, err := s.RunScheduleNow(r.Context(), body.ID, actor, source, intent)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, 200, job)
	})

	mux.HandleFunc("/api/agent-guide", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(AgentGuideText()))
	})

	if uiFS != nil {
		fileServer := http.FileServer(http.FS(uiFS))
		mux.Handle("/", fileServer)
	}

	return mux
}

// AgentGuideText returns concise, actionable instructions for AI agents controlling this PC via IronHost.
func AgentGuideText() string {
	return `# Bluetooth Studio — IronHost Agent Control Guide

You are controlling Bluetooth Studio on this computer via IronHost (exec).
Every btstudio CLI command talks to the running desktop UI over http://127.0.0.1:17420
so the user sees every setting change, pairing attempt, OBEX packet, and intent live on screen.

ALWAYS pass --actor "ironhost-agent" and --intent "<short plain-language reason>" on mutations.
Pass --json on any command for machine-readable output.

## Inspect state & btserver defaults
  btstudio status --json
  btstudio defaults --json

## Local adapter & presented computer name (Ubuntu live / Windows read-only)
  btstudio adapter info --json
  btstudio adapter rename --name "NokiaTestPC" --actor ironhost-agent --intent "Test presented name during pairing" --json
  btstudio adapter mode --connectable=true --discoverable=true --actor ironhost-agent --intent "Make PC discoverable for phone"

## Discovery, pairing & paired devices
  btstudio scan --duration 8 --actor ironhost-agent --intent "Find nearby Nokia phones" --json
  btstudio paired --json
  btstudio pair --mac AA:BB:CC:DD:EE:FF --pin 0000 --mitm=false --auto-accept=true --actor ironhost-agent --intent "Pair Nokia via SSP" --json
  btstudio unpair --mac AA:BB:CC:DD:EE:FF --actor ironhost-agent --intent "Reset pairing bond" --json
  btstudio autopair --code 482910 --pin 0000 --minutes 10 --actor ironhost-agent --intent "Watch for phone renamed to 6-digit code"

## OBEX Object Push (0x1105) file transfer experiments
  btstudio send --mac AA:BB:CC:DD:EE:FF --preset nokia_jpg --actor ironhost-agent --intent "Baseline 240x320 JPEG push with btserver defaults" --json
  btstudio send --mac AA:BB:CC:DD:EE:FF --file ./sample.mp3 --chunk-size 4096 --delay-ms 10 --name-override "שלום.mp3" --name-encoding utf16be_bom --actor ironhost-agent --intent "Test 4KB chunks + Hebrew BOM filename" --json
  btstudio send --mac AA:BB:CC:DD:EE:FF --preset prompt_0b --name-override "Line1\nLine2" --method prompt_only_probe --actor ironhost-agent --intent "Probe phone accept-prompt newline rendering" --json

## Inbound OBEX receiver (Phone -> PC)
  btstudio receiver start --actor ironhost-agent --intent "Listen for files sent from Nokia phone"
  btstudio receiver stop --actor ironhost-agent --intent "Stop OBEX listener"

## Updates (Iron release channel)
  btstudio update check --json
  btstudio update apply --actor ironhost-agent --intent "Update Bluetooth Studio to latest signed release"
`
}

func actorMeta(r *http.Request) (actor, source, intent string) {
	actor = strings.TrimSpace(r.Header.Get("X-BTStudio-Actor"))
	source = strings.TrimSpace(r.Header.Get("X-BTStudio-Source"))
	intent = strings.TrimSpace(r.Header.Get("X-BTStudio-Intent"))
	if actor == "" {
		actor = "user"
	}
	if source == "" {
		source = "ui"
	}
	return
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
