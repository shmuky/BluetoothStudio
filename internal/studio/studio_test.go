package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shmuky/BluetoothStudio/internal/bluetooth"
	"github.com/shmuky/BluetoothStudio/internal/obex"
)

func TestStudioSendAndAgentControlLock(t *testing.T) {
	st := New(bluetooth.NewMockBackend(), t.TempDir())
	srv := httptest.NewServer(st.NewHTTPHandler(nil))
	defer srv.Close()

	// 1. Agent sends a file via HTTP API (simulating btstudio CLI from IronHost)
	cfg := obex.DefaultSendConfig()
	cfg.PreSendDelayMs = 0
	cfg.InterChunkDelayMs = 0

	body, _ := json.Marshal(SendRequest{
		TargetMAC:       "AA:BB:CC:11:22:33",
		SyntheticPreset: "nokia_jpg",
		Config:          &cfg,
		Intent:          "Verify baseline 240x320 JPEG push",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/transfer/send", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BTStudio-Actor", "ironhost-agent")
	req.Header.Set("X-BTStudio-Source", "cli")
	req.Header.Set("X-BTStudio-Intent", "Verify baseline 240x320 JPEG push")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("send request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	var exp ExperimentRecord
	if err := json.NewDecoder(resp.Body).Decode(&exp); err != nil {
		t.Fatalf("decode experiment: %v", err)
	}
	if !exp.Report.Success || exp.Actor != "ironhost-agent" {
		t.Fatalf("unexpected experiment result: %+v", exp)
	}

	// 2. User enables Agent Control Lock — subsequent agent CLI mutations must be rejected
	st.SetAgentLocked(true)

	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/adapter/name", bytes.NewReader([]byte(`{"name":"Hijack"}`)))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-BTStudio-Actor", "ironhost-agent")
	req2.Header.Set("X-BTStudio-Source", "cli")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("locked request error: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode == 200 {
		t.Fatalf("expected locked agent mutation to be blocked, got 200")
	}
}

func TestStatusNeverSerializesNullArrays(t *testing.T) {
	st := New(bluetooth.NewMockBackend(), t.TempDir())
	srv := httptest.NewServer(st.NewHTTPHandler(nil))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status failed: %v", err)
	}
	defer resp.Body.Close()

	var raw map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	for _, field := range []string{"paired_devices", "discovered_devices", "recent_activity", "experiments", "sweeps", "profiles", "saved_configs", "schedules", "inbound_files", "knowledge_base"} {
		if raw[field] == nil {
			t.Fatalf("field %q serialized as null instead of []", field)
		}
	}
}

func TestSavedConfigsUniqueRandomNameAndBatchSchedule(t *testing.T) {
	st := New(bluetooth.NewMockBackend(), t.TempDir())

	// 1. Unique random names with omit / custom / auto extension modes
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		n := st.GenerateUniqueRandomName(8, "omit", "", "video.mp4")
		if len(n) != 8 || seen[n] {
			t.Fatalf("expected unique 8-char alphanumeric name without extension, got %q", n)
		}
		seen[n] = true
	}
	withCustom := st.GenerateUniqueRandomName(8, "custom", "mp4", "ignored.bin")
	if len(withCustom) != 12 || withCustom[8:] != ".mp4" {
		t.Fatalf("expected custom .mp4 extension, got %q", withCustom)
	}
	withAuto := st.GenerateUniqueRandomName(8, "auto", "", "clip.jpg")
	if len(withAuto) != 12 || withAuto[8:] != ".jpg" {
		t.Fatalf("expected auto .jpg extension, got %q", withAuto)
	}

	// 2. Save a fully customized send config with RandomName=true and ExtensionMode="omit"
	cfg := obex.DefaultSendConfig()
	cfg.PreSendDelayMs = 0
	cfg.InterChunkDelayMs = 0
	sc, err := st.UpsertSavedConfig(SavedSendConfig{
		Name:            "Fast Random Text",
		TargetMAC:       "00:1A:7D:32:10:4F",
		SyntheticPreset: "text_1kb",
		RandomName:      true,
		RandomNameLen:   8,
		ExtensionMode:   "omit",
		Config:          cfg,
	}, "user", "ui", "test save")
	if err != nil {
		t.Fatalf("UpsertSavedConfig failed: %v", err)
	}

	// 3. Create a schedule batch that sends this config 2 times
	job, err := st.UpsertSchedule(ScheduleJob{
		Name:                "Test Batch",
		TargetMAC:           "00:1A:7D:32:10:4F",
		Items:               []ScheduleBatchItem{{SavedConfigID: sc.ID, Count: 2}},
		IntervalSeconds:     60,
		DelayBetweenItemsMs: 0,
	}, "user", "ui", "test schedule")
	if err != nil {
		t.Fatalf("UpsertSchedule failed: %v", err)
	}

	// 4. Execute batch immediately and verify 2 unique random filenames were sent (no extension)
	ran, err := st.RunScheduleNow(context.Background(), job.ID, "user", "ui", "run batch")
	if err != nil {
		t.Fatalf("RunScheduleNow failed: %v", err)
	}
	if ran.TotalSent != 2 || ran.TotalFailed != 0 || ran.RunsCompleted != 1 {
		t.Fatalf("unexpected schedule counters: %+v", ran)
	}
	snap := st.Snapshot(context.Background())
	if len(snap.Experiments) < 2 {
		t.Fatalf("expected >=2 experiments, got %d", len(snap.Experiments))
	}
	n1 := snap.Experiments[0].Report.FileNameSent
	n2 := snap.Experiments[1].Report.FileNameSent
	if n1 == n2 || len(n1) != 8 || len(n2) != 8 {
		t.Fatalf("expected 2 distinct 8-char extensionless random names, got %q and %q", n1, n2)
	}
}

