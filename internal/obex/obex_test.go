package obex

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"
)

func TestUTF16BEBOMEncodingForHebrew(t *testing.T) {
	hebrew := "שלום.jpg"
	withBOM := EncodeUTF16BE(hebrew, NameEncodingUTF16BEBOM)
	if len(withBOM) < 4 || withBOM[0] != 0xFE || withBOM[1] != 0xFF {
		t.Fatalf("expected leading U+FEFF BOM, got %x", withBOM[:4])
	}
	if withBOM[len(withBOM)-2] != 0x00 || withBOM[len(withBOM)-1] != 0x00 {
		t.Fatalf("expected trailing UTF-16BE NUL terminator")
	}
	if got := DecodeUTF16BE(withBOM); got != hebrew {
		t.Fatalf("roundtrip mismatch: got %q, want %q", got, hebrew)
	}

	noBOM := EncodeUTF16BE(hebrew, NameEncodingUTF16BENoBOM)
	if noBOM[0] == 0xFE && noBOM[1] == 0xFF {
		t.Fatalf("expected no BOM for utf16be_no_bom")
	}
	if got := DecodeUTF16BE(noBOM); got != hebrew {
		t.Fatalf("no-BOM decode mismatch: got %q, want %q", got, hebrew)
	}
}

func TestBtServerDefaultsAndTimeoutFormula(t *testing.T) {
	cfg := DefaultSendConfig()
	if cfg.ChunkSize != 8192 || cfg.InterChunkDelayMs != 30 || cfg.PreSendDelayMs != 2500 {
		t.Fatalf("defaults do not match btserver: %+v", cfg)
	}
	if !cfg.IncludeLengthHeader || cfg.NameEncoding != NameEncodingUTF16BEBOM {
		t.Fatalf("expected Length header + UTF-16BE BOM by default")
	}
	// Small file clamps to floor 12s
	if got := cfg.ResolvePushTimeout(1024); got != 12*time.Second {
		t.Fatalf("expected 12s floor, got %v", got)
	}
	// Max deliverable at defaults: (1800*1000 / 180) * 8192 = 81,920,000 bytes
	if got := cfg.EstimateMaxDeliverableBytes(); got != 81920000 {
		t.Fatalf("expected 81920000 max deliverable bytes, got %d", got)
	}
}

func TestPushReceiveLoopbackChunked(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	payload := bytes.Repeat([]byte("NOKIA3210-OBEX-TEST-"), 1500) // 30,000 bytes
	cfg := DefaultSendConfig()
	cfg.ChunkSize = 2048
	cfg.InterChunkDelayMs = 0
	cfg.PreSendDelayMs = 0
	cfg.TypeHeader = "application/octet-stream"

	type recvRes struct {
		file InboundFile
		data []byte
		err  error
	}
	ch := make(chan recvRes, 1)
	go func() {
		f, d, err := Receive(c2, "AA:BB:CC:11:22:33", 4096)
		ch <- recvRes{f, d, err}
	}()

	rep := Push(context.Background(), c1, "AA:BB:CC:11:22:33", "שלום_test.bin", payload, cfg, nil)
	if !rep.Success {
		t.Fatalf("Push failed: %s", rep.Error)
	}
	if rep.NegotiatedMaxPkt != 4096 {
		t.Fatalf("expected negotiated max packet 4096, got %d", rep.NegotiatedMaxPkt)
	}

	res := <-ch
	if res.err != nil {
		t.Fatalf("Receive failed: %v", res.err)
	}
	if res.file.RawName != "שלום_test.bin" {
		t.Fatalf("expected filename 'שלום_test.bin', got %q", res.file.RawName)
	}
	if res.file.TypeHeader != "application/octet-stream" {
		t.Fatalf("expected Type header 'application/octet-stream', got %q", res.file.TypeHeader)
	}
	if res.file.DeclaredLen == nil || int(*res.file.DeclaredLen) != len(payload) {
		t.Fatalf("expected declared Length %d, got %v", len(payload), res.file.DeclaredLen)
	}
	if !bytes.Equal(res.data, payload) {
		t.Fatalf("received payload mismatch: got %d bytes, want %d", len(res.data), len(payload))
	}
}
