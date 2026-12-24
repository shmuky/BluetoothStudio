package obex

import (
	"encoding/binary"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// EncodeUTF16BE encodes a Go string into UTF-16BE bytes according to NameEncoding.
func EncodeUTF16BE(s string, enc NameEncoding) []byte {
	if enc == NameEncodingOmit {
		return nil
	}
	var prefix, suffix string
	switch enc {
	case NameEncodingUTF16BEBOM:
		prefix = "\uFEFF"
		suffix = "\x00"
	case NameEncodingUTF16BENoBOM:
		suffix = "\x00"
	case NameEncodingUTF16BENoNul:
		prefix = "\uFEFF"
	default:
		prefix = "\uFEFF"
		suffix = "\x00"
	}
	units := utf16.Encode([]rune(prefix + s + suffix))
	out := make([]byte, len(units)*2)
	for i, u := range units {
		binary.BigEndian.PutUint16(out[i*2:], u)
	}
	return out
}

// DecodeUTF16BE decodes a UTF-16BE OBEX string header, stripping optional BOM and trailing NULs.
func DecodeUTF16BE(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	n := len(raw) / 2
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = binary.BigEndian.Uint16(raw[i*2:])
	}
	s := string(utf16.Decode(units))
	s = strings.TrimPrefix(s, "\uFEFF")
	s = strings.TrimRight(s, "\x00")
	return s
}

// BuildConnectPacket constructs a 7-byte OBEX CONNECT packet.
func BuildConnectPacket(version, flags byte, maxPacket int) []byte {
	if maxPacket < 255 {
		maxPacket = 255
	}
	if maxPacket > 65535 {
		maxPacket = 65535
	}
	pkt := make([]byte, 7)
	pkt[0] = OpConnect
	binary.BigEndian.PutUint16(pkt[1:3], 7)
	pkt[3] = version
	pkt[4] = flags
	binary.BigEndian.PutUint16(pkt[5:7], uint16(maxPacket))
	return pkt
}

// BuildConnectResponse constructs a 7-byte OBEX CONNECT response packet.
func BuildConnectResponse(status, version, flags byte, maxPacket int) []byte {
	pkt := make([]byte, 7)
	pkt[0] = status
	binary.BigEndian.PutUint16(pkt[1:3], 7)
	pkt[3] = version
	pkt[4] = flags
	binary.BigEndian.PutUint16(pkt[5:7], uint16(maxPacket))
	return pkt
}

// BuildSimpleResponse constructs a 3-byte OBEX status response packet.
func BuildSimpleResponse(status byte) []byte {
	return []byte{status, 0x00, 0x03}
}

// BuildDisconnectPacket constructs a 3-byte OBEX DISCONNECT packet.
func BuildDisconnectPacket() []byte {
	return []byte{OpDisconnect, 0x00, 0x03}
}

// AppendHeader appends an OBEX variable-length header (0x00/0x40 encoding: 1B ID + 2B total len + payload).
func AppendHeader(dst []byte, id byte, payload []byte) []byte {
	total := 3 + len(payload)
	dst = append(dst, id, byte(total>>8), byte(total))
	dst = append(dst, payload...)
	return dst
}

// AppendByteHeader appends an OBEX 1-byte quantity header (0x80 encoding: 1B ID + 1B value).
func AppendByteHeader(dst []byte, id byte, val byte) []byte {
	return append(dst, id, val)
}

// AppendUint32Header appends an OBEX 4-byte integer header (0xC0 encoding: 1B ID + 4B big-endian uint32).
func AppendUint32Header(dst []byte, id byte, val uint32) []byte {
	var buf [5]byte
	buf[0] = id
	binary.BigEndian.PutUint32(buf[1:5], val)
	return append(dst, buf[:]...)
}

// ReadPacket reads a complete length-prefixed OBEX packet from r.
func ReadPacket(r io.Reader) ([]byte, error) {
	var hdr [3]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	totalLen := int(binary.BigEndian.Uint16(hdr[1:3]))
	if totalLen < 3 {
		return nil, fmt.Errorf("invalid OBEX packet length %d", totalLen)
	}
	pkt := make([]byte, totalLen)
	copy(pkt[:3], hdr[:])
	if totalLen > 3 {
		if _, err := io.ReadFull(r, pkt[3:]); err != nil {
			return nil, err
		}
	}
	return pkt, nil
}

// ParsedHeaders holds headers extracted from an OBEX packet.
type ParsedHeaders struct {
	Name          string
	HasName       bool
	Length        *uint32
	Type          string
	Description   string
	Body          []byte
	EndOfBody     []byte
	HasEndOfBody  bool
	SRMEnabled    bool
	SRMWait       bool
	AllHeaderInfo map[string]string
}

// ParseHeaders parses OBEX headers starting at offset (3 for PUT/response, 7 for CONNECT).
// Unknown headers are cleanly skipped using the OBEX top-2-bit encoding mask.
func ParseHeaders(pkt []byte, startOffset int) (ParsedHeaders, error) {
	res := ParsedHeaders{AllHeaderInfo: map[string]string{}}
	i := startOffset
	for i < len(pkt) {
		id := pkt[i]
		enc := id & 0xC0
		switch enc {
		case 0x00, 0x40: // 2-byte length prefix (includes 3-byte header)
			if i+3 > len(pkt) {
				return res, fmt.Errorf("truncated OBEX header 0x%02X at offset %d", id, i)
			}
			hlen := int(binary.BigEndian.Uint16(pkt[i+1 : i+3]))
			if hlen < 3 || i+hlen > len(pkt) {
				return res, fmt.Errorf("invalid OBEX header 0x%02X length %d at offset %d", id, hlen, i)
			}
			val := pkt[i+3 : i+hlen]
			switch id {
			case HdrName:
				res.Name = DecodeUTF16BE(val)
				res.HasName = true
				res.AllHeaderInfo["Name (0x01)"] = fmt.Sprintf("%q (%d wire bytes)", res.Name, len(val))
			case HdrDescription:
				res.Description = DecodeUTF16BE(val)
				res.AllHeaderInfo["Description (0x05)"] = res.Description
			case HdrType:
				res.Type = strings.TrimRight(string(val), "\x00")
				res.AllHeaderInfo["Type (0x42)"] = res.Type
			case HdrBody:
				res.Body = append(res.Body, val...)
			case HdrEndOfBody:
				res.EndOfBody = append(res.EndOfBody, val...)
				res.HasEndOfBody = true
			default:
				res.AllHeaderInfo[fmt.Sprintf("0x%02X", id)] = fmt.Sprintf("%d bytes", len(val))
			}
			i += hlen
		case 0x80: // 1-byte quantity
			if i+2 > len(pkt) {
				return res, fmt.Errorf("truncated 1-byte OBEX header 0x%02X", id)
			}
			v := pkt[i+1]
			switch id {
			case HdrSRM:
				if v == 0x01 {
					res.SRMEnabled = true
				}
				res.AllHeaderInfo["SRM (0x97)"] = fmt.Sprintf("0x%02X", v)
			case HdrSRMParam:
				if v == 0x01 {
					res.SRMWait = true
				}
				res.AllHeaderInfo["SRMParam (0x98)"] = fmt.Sprintf("0x%02X", v)
			default:
				res.AllHeaderInfo[fmt.Sprintf("0x%02X", id)] = fmt.Sprintf("0x%02X", v)
			}
			i += 2
		case 0xC0: // 4-byte quantity
			if i+5 > len(pkt) {
				return res, fmt.Errorf("truncated 4-byte OBEX header 0x%02X", id)
			}
			v := binary.BigEndian.Uint32(pkt[i+1 : i+5])
			if id == HdrLength {
				val := v
				res.Length = &val
				res.AllHeaderInfo["Length (0xC3)"] = fmt.Sprintf("%d bytes", v)
			} else {
				res.AllHeaderInfo[fmt.Sprintf("0x%02X", id)] = fmt.Sprintf("%d", v)
			}
			i += 5
		}
	}
	return res, nil
}

// SafeFilename sanitizes an inbound filename for disk storage (mirroring btserver WindowsObexTransport.SafeName).
func SafeFilename(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return DefaultInboundFallbackFilename
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == '<' || r == '>' || r == ':' || r == '"' || r == '/' || r == '\\' || r == '|' || r == '?' || r == '*':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Trim(b.String(), ". ")
	if cleaned == "" {
		return DefaultInboundFallbackFilename
	}
	return cleaned
}
