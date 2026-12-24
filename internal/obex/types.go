package obex

import (
	"fmt"
	"math"
	"time"
)

// OBEX 1.0 opcodes (matching btserver WindowsObexTransport.cs).
const (
	OpConnect    byte = 0x80
	OpDisconnect byte = 0x81
	OpPut        byte = 0x02
	OpPutFinal   byte = 0x82
	OpAbort      byte = 0xFF
)

// OBEX 1.0 / 1.2+ header IDs.
const (
	HdrName        byte = 0x01 // Null-terminated UTF-16BE string
	HdrDescription byte = 0x05 // Null-terminated UTF-16BE string
	HdrType        byte = 0x42 // Byte sequence (usually NUL-terminated ASCII MIME type)
	HdrBody        byte = 0x48 // Byte sequence
	HdrEndOfBody   byte = 0x49 // Byte sequence
	HdrSRM         byte = 0x97 // 1-byte quantity: 0x01 = Enable Single Response Mode (OBEX 1.2+)
	HdrSRMParam    byte = 0x98 // 1-byte quantity: 0x01 = Wait
	HdrLength      byte = 0xC3 // 4-byte unsigned integer (big-endian)
)

// OBEX 1.0 response status codes (with Final bit 0x80 set).
const (
	StatusContinue       byte = 0x90
	StatusOK             byte = 0xA0
	StatusBadRequest     byte = 0xC0
	StatusUnauthorized   byte = 0xC1
	StatusForbidden      byte = 0xC3
	StatusNotFound       byte = 0xC4
	StatusNotAcceptable  byte = 0xC6
	StatusRequestTooBig  byte = 0xCD
	StatusUnsupportedTyp byte = 0xCF
	StatusInternalError  byte = 0xD0
	StatusNotImplemented byte = 0xD1
	StatusServiceUnavail byte = 0xD3
)

// Exact btserver defaults & bounds (from ObexSendSettings.cs and WindowsObexTransport.cs).
const (
	DefaultVersion                  byte = 0x10 // OBEX 1.0
	DefaultFlags                    byte = 0x00
	DefaultLocalMaxPacket           int  = 8192 // 0x2000
	FallbackRemoteMaxPacket         int  = 1024
	DefaultChunkSize                int  = 8192
	MinChunkSize                    int  = 256
	MaxChunkSize                    int  = 65000
	DefaultInterChunkDelayMs        int  = 30
	MinInterChunkDelayMs            int  = 0
	MaxInterChunkDelayMs            int  = 2000
	DefaultPreSendDelayMs           int  = 2500
	MinEstimatedPushTimeoutSeconds  int  = 12
	MaxPushTimeoutSeconds           int  = 1800
	MinPushTimeoutOverrideSeconds   int  = 5
	EstimatedChunkOverheadMs        int  = 150
	BtServerDefaultRetryAttempts    int  = 6
	BtServerRecommendedTitleMaxLen  int  = 40
	BtServerRecommendedSlugMaxLen   int  = 24
	DefaultInboundFallbackFilename       = "incoming.bin"
)

// SendMethod controls how OBEX PUT packets are framed and paced.
type SendMethod string

const (
	// MethodChunkedPaced is btserver's production method: hand-rolled paced OBEX PUT -> PUT-Final.
	MethodChunkedPaced SendMethod = "chunked_paced"
	// MethodSingleShotUnpaced blasts chunks back-to-back with 0ms delay (reproduces ObexWebRequest behavior).
	MethodSingleShotUnpaced SendMethod = "single_shot_unpaced"
	// MethodSinglePacketPutFinal attempts to send the entire file in one PUT-Final packet (fails if > remoteMaxPacket).
	MethodSinglePacketPutFinal SendMethod = "single_packet_put_final"
	// MethodMultiFileSession sends multiple copies/files over a single OBEX CONNECT..DISCONNECT session to test session reuse.
	MethodMultiFileSession SendMethod = "multi_file_session"
	// MethodPromptOnlyProbe sends a tiny or 0-byte payload with a custom Name header to probe the phone's accept prompt rendering.
	MethodPromptOnlyProbe SendMethod = "prompt_only_probe"
)

// NameEncoding controls exact UTF-16BE framing of the OBEX Name (0x01) header.
type NameEncoding string

const (
	// NameEncodingUTF16BEBOM prepends U+FEFF and appends U+0000 (btserver default; fixes Nokia Hebrew first-glyph bug).
	NameEncodingUTF16BEBOM NameEncoding = "utf16be_bom"
	// NameEncodingUTF16BENoBOM omits U+FEFF (useful for reproducing the Nokia Hebrew first-glyph bug).
	NameEncodingUTF16BENoBOM NameEncoding = "utf16be_no_bom"
	// NameEncodingUTF16BENoNul prepends U+FEFF but omits the trailing NUL terminator (tests strict OBEX parsers).
	NameEncodingUTF16BENoNul NameEncoding = "utf16be_no_nul"
	// NameEncodingOmit omits the Name header entirely.
	NameEncodingOmit NameEncoding = "omit"
)

// SendConfig exposes every tunable OBEX Object Push parameter for dumb-phone limit testing.
type SendConfig struct {
	Method               SendMethod   `json:"method"`
	ChunkSize            int          `json:"chunk_size"`
	InterChunkDelayMs    int          `json:"inter_chunk_delay_ms"`
	PreSendDelayMs       int          `json:"pre_send_delay_ms"`
	LocalMaxPacket       int          `json:"local_max_packet"`
	ObexVersion          byte         `json:"obex_version"`
	ObexFlags            byte         `json:"obex_flags"`
	PushTimeoutSeconds   *int         `json:"push_timeout_seconds,omitempty"`
	MaxRetries           int          `json:"max_retries"`
	RetryBaseBackoffMs   int          `json:"retry_base_backoff_ms"`
	NameOverride         string       `json:"name_override,omitempty"`
	NameEncoding         NameEncoding `json:"name_encoding"`
	IncludeLengthHeader  bool         `json:"include_length_header"`
	LengthOverride       *uint32      `json:"length_override,omitempty"`
	TypeHeader           string       `json:"type_header,omitempty"`
	TypeNullTerminated   bool         `json:"type_null_terminated"`
	DescriptionHeader    string       `json:"description_header,omitempty"`
	SendDisconnect       bool         `json:"send_disconnect"`
	EnableSRM            bool         `json:"enable_srm"`             // Request OBEX 1.2+ Single Response Mode (0x97=0x01)
	MultiFileCount       int          `json:"multi_file_count,omitempty"`
	RFCOMMChannel        int          `json:"rfcomm_channel,omitempty"` // 0 = auto SDP lookup for UUID 0x1105
}

// DefaultSendConfig returns exact btserver production defaults (WindowsObexTransport.cs + ObexSendSettings.cs).
func DefaultSendConfig() SendConfig {
	return SendConfig{
		Method:              MethodChunkedPaced,
		ChunkSize:           DefaultChunkSize,
		InterChunkDelayMs:   DefaultInterChunkDelayMs,
		PreSendDelayMs:      DefaultPreSendDelayMs,
		LocalMaxPacket:      DefaultLocalMaxPacket,
		ObexVersion:         DefaultVersion,
		ObexFlags:           DefaultFlags,
		PushTimeoutSeconds:  nil, // dynamic estimate
		MaxRetries:          1,   // single attempt in lab mode; btserver production uses 6
		RetryBaseBackoffMs:  2000,
		NameEncoding:        NameEncodingUTF16BEBOM,
		IncludeLengthHeader: true,
		TypeNullTerminated:  true,
		SendDisconnect:      true,
		MultiFileCount:      1,
		RFCOMMChannel:       0,
	}
}

// BtServerProductionRetryConfig returns DefaultSendConfig with btserver's 6-attempt retry profile.
func BtServerProductionRetryConfig() SendConfig {
	cfg := DefaultSendConfig()
	cfg.MaxRetries = BtServerDefaultRetryAttempts
	cfg.RetryBaseBackoffMs = 2000
	return cfg
}

// Normalize clamps numeric parameters to safe protocol bounds while preserving deliberate edge-case experiments.
func (c SendConfig) Normalize() SendConfig {
	if c.Method == "" {
		c.Method = MethodChunkedPaced
	}
	if c.ChunkSize <= 0 {
		c.ChunkSize = DefaultChunkSize
	}
	if c.ChunkSize < 16 {
		c.ChunkSize = 16
	}
	if c.ChunkSize > MaxChunkSize {
		c.ChunkSize = MaxChunkSize
	}
	if c.InterChunkDelayMs < 0 {
		c.InterChunkDelayMs = 0
	}
	if c.InterChunkDelayMs > 10000 {
		c.InterChunkDelayMs = 10000
	}
	if c.PreSendDelayMs < 0 {
		c.PreSendDelayMs = 0
	}
	if c.LocalMaxPacket <= 0 {
		c.LocalMaxPacket = DefaultLocalMaxPacket
	}
	if c.LocalMaxPacket < 255 {
		c.LocalMaxPacket = 255
	}
	if c.LocalMaxPacket > 65535 {
		c.LocalMaxPacket = 65535
	}
	if c.ObexVersion == 0 {
		c.ObexVersion = DefaultVersion
	}
	if c.NameEncoding == "" {
		c.NameEncoding = NameEncodingUTF16BEBOM
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 1
	}
	if c.RetryBaseBackoffMs <= 0 {
		c.RetryBaseBackoffMs = 2000
	}
	if c.MultiFileCount <= 0 {
		c.MultiFileCount = 1
	}
	if c.Method == MethodSingleShotUnpaced {
		c.InterChunkDelayMs = 0
	}
	return c
}

// ResolvePushTimeout mirrors WindowsObexTransport.ResolvePushTimeout.
func (c SendConfig) ResolvePushTimeout(contentLength int) time.Duration {
	if c.PushTimeoutSeconds != nil && *c.PushTimeoutSeconds > 0 {
		sec := *c.PushTimeoutSeconds
		if sec < MinPushTimeoutOverrideSeconds {
			sec = MinPushTimeoutOverrideSeconds
		}
		if sec > MaxPushTimeoutSeconds {
			sec = MaxPushTimeoutSeconds
		}
		return time.Duration(sec) * time.Second
	}
	chunkSize := c.ChunkSize
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}
	effectiveLen := contentLength
	if c.Method == MethodMultiFileSession && c.MultiFileCount > 1 {
		effectiveLen = contentLength * c.MultiFileCount
	}
	estChunks := int(math.Ceil(float64(effectiveLen) / float64(chunkSize)))
	if estChunks < 1 {
		estChunks = 1
	}
	estSeconds := float64(estChunks) * float64(c.InterChunkDelayMs+EstimatedChunkOverheadMs) / 1000.0
	if estSeconds < float64(MinEstimatedPushTimeoutSeconds) {
		estSeconds = float64(MinEstimatedPushTimeoutSeconds)
	}
	if estSeconds > float64(MaxPushTimeoutSeconds) {
		estSeconds = float64(MaxPushTimeoutSeconds)
	}
	return time.Duration(math.Ceil(estSeconds)) * time.Second
}

// EstimateMaxDeliverableBytes mirrors ObexSendSettings.EstimateMaxDeliverableBytes.
func (c SendConfig) EstimateMaxDeliverableBytes() int64 {
	budgetSec := MaxPushTimeoutSeconds
	if c.PushTimeoutSeconds != nil && *c.PushTimeoutSeconds > 0 {
		budgetSec = *c.PushTimeoutSeconds
	}
	chunkSize := c.ChunkSize
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}
	perChunkMs := c.InterChunkDelayMs + EstimatedChunkOverheadMs
	if perChunkMs <= 0 {
		perChunkMs = 1
	}
	maxChunks := int64(budgetSec*1000) / int64(perChunkMs)
	if maxChunks < 1 {
		maxChunks = 1
	}
	return maxChunks * int64(chunkSize)
}

// PacketTrace captures wire-level telemetry for every OBEX packet exchanged.
type PacketTrace struct {
	Index        int     `json:"index"`
	Phase        string  `json:"phase"` // "CONNECT", "PUT", "PUT_FINAL", "DISCONNECT"
	FileIndex    int     `json:"file_index,omitempty"`
	OpcodeHex    string  `json:"opcode_hex"`
	WireBytes    int     `json:"wire_bytes"`
	BodyBytes    int     `json:"body_bytes"`
	Offset       int     `json:"offset"`
	TotalBytes   int     `json:"total_bytes"`
	ResponseHex  string  `json:"response_hex"`
	ResponseName string  `json:"response_name"`
	SendMs       float64 `json:"send_ms"`
	AckWaitMs    float64 `json:"ack_wait_ms"`
	ThroughputKB float64 `json:"throughput_kbps"`
	Note         string  `json:"note,omitempty"`
	Timestamp    string  `json:"timestamp"`
}

// TransferReport summarizes a completed or failed OBEX push experiment.
type TransferReport struct {
	Success            bool          `json:"success"`
	Error              string        `json:"error,omitempty"`
	TargetMAC          string        `json:"target_mac"`
	FileNameSent       string        `json:"file_name_sent"`
	NameHeaderBytes    int           `json:"name_header_bytes"`
	PayloadBytes       int           `json:"payload_bytes"`
	NegotiatedMaxPkt   int           `json:"negotiated_max_packet"`
	RemoteObexVersion  string        `json:"remote_obex_version,omitempty"`
	EffectiveChunkSize int           `json:"effective_chunk_size"`
	PacketCount        int           `json:"packet_count"`
	TotalDurationMs    float64       `json:"total_duration_ms"`
	AvgThroughputKB    float64       `json:"avg_throughput_kbps"`
	DataThroughputKB   float64       `json:"data_throughput_kbps"`
	SRMNegotiated      bool          `json:"srm_negotiated"`
	FirstAckWaitMs     float64       `json:"first_ack_wait_ms"`
	EstimatedTimeoutS  int           `json:"estimated_timeout_s"`
	Config             SendConfig    `json:"config"`
	Packets            []PacketTrace `json:"packets"`
}

// InboundFile represents a file received from a phone via the OBEX OPP listener.
type InboundFile struct {
	ID            string            `json:"id"`
	ReceivedAt    string            `json:"received_at"`
	RemoteMAC     string            `json:"remote_mac"`
	RawName       string            `json:"raw_name"`
	SafeName      string            `json:"safe_name"`
	Size          int               `json:"size"`
	DeclaredLen   *uint32           `json:"declared_length,omitempty"`
	TypeHeader    string            `json:"type_header,omitempty"`
	RemoteMaxPkt  int               `json:"remote_max_packet"`
	PacketCount   int               `json:"packet_count"`
	DurationMs    float64           `json:"duration_ms"`
	HeadersSeen   map[string]string `json:"headers_seen"`
	SavedPath     string            `json:"saved_path,omitempty"`
	PreviewText   string            `json:"preview_text,omitempty"`
	Packets       []PacketTrace     `json:"packets"`
}

// StatusName returns a human-readable OBEX response status name.
func StatusName(code byte) string {
	switch code {
	case StatusContinue:
		return "Continue (0x90)"
	case StatusOK:
		return "OK (0xA0)"
	case StatusBadRequest:
		return "Bad Request (0xC0)"
	case StatusUnauthorized:
		return "Unauthorized (0xC1)"
	case StatusForbidden:
		return "Forbidden (0xC3)"
	case StatusNotFound:
		return "Not Found (0xC4)"
	case StatusNotAcceptable:
		return "Not Acceptable (0xC6)"
	case StatusRequestTooBig:
		return "Request Entity Too Large (0xCD)"
	case StatusUnsupportedTyp:
		return "Unsupported Media Type (0xCF)"
	case StatusInternalError:
		return "Internal Server Error (0xD0)"
	case StatusNotImplemented:
		return "Not Implemented (0xD1)"
	case StatusServiceUnavail:
		return "Service Unavailable (0xD3)"
	default:
		return fmt.Sprintf("Unknown (0x%02X)", code)
	}
}
