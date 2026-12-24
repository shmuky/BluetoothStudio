package studio

import (
	"bytes"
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
	for _, field := range []string{"paired_devices", "discovered_devices", "recent_activity", "experiments", "inbound_files", "knowledge_base"} {
		if raw[field] == nil {
			t.Fatalf("field %q serialized as null instead of []", field)
		}
	}
}
