package obex

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"time"
)

// PacketCallback is invoked after each OBEX packet exchange for live UI/agent streaming.
type PacketCallback func(PacketTrace)

// Push executes a hand-rolled OBEX 1.0 Object Push over an already-connected RFCOMM stream.
// Mirrors btserver's PushObjectPush while exposing every configurable knob for limit testing.
func Push(
	ctx context.Context,
	conn io.ReadWriteCloser,
	targetMAC string,
	fileName string,
	content []byte,
	cfg SendConfig,
	onPacket PacketCallback,
) TransferReport {
	cfg = cfg.Normalize()
	if cfg.NameOverride != "" {
		fileName = cfg.NameOverride
	}
	if cfg.Method == MethodPromptOnlyProbe && len(content) > 64 {
		content = content[:0]
	}

	nameBytes := EncodeUTF16BE(fileName, cfg.NameEncoding)
	report := TransferReport{
		TargetMAC:         targetMAC,
		FileNameSent:      fileName,
		NameHeaderBytes:   len(nameBytes),
		PayloadBytes:      len(content),
		EstimatedTimeoutS: int(cfg.ResolvePushTimeout(len(content)).Seconds()),
		Config:            cfg,
		Packets:           make([]PacketTrace, 0, 16),
	}

	startAll := time.Now()
	pktIndex := 0
	record := func(tr PacketTrace) {
		pktIndex++
		tr.Index = pktIndex
		tr.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
		report.Packets = append(report.Packets, tr)
		if onPacket != nil {
			onPacket(tr)
		}
	}

	// 1. OBEX CONNECT
	connectPkt := BuildConnectPacket(cfg.ObexVersion, cfg.ObexFlags, cfg.LocalMaxPacket)
	tSend := time.Now()
	if _, err := conn.Write(connectPkt); err != nil {
		report.Error = fmt.Sprintf("write CONNECT failed: %v", err)
		report.TotalDurationMs = msSince(startAll)
		return report
	}
	sendMs := msSince(tSend)

	tAck := time.Now()
	resp, err := ReadPacket(conn)
	ackMs := msSince(tAck)
	if err != nil {
		report.Error = fmt.Sprintf("read CONNECT response failed: %v", err)
		report.TotalDurationMs = msSince(startAll)
		return report
	}

	remoteMax := FallbackRemoteMaxPacket
	if len(resp) >= 7 {
		report.RemoteObexVersion = fmt.Sprintf("0x%02X", resp[3])
		remoteMax = int(binary.BigEndian.Uint16(resp[5:7]))
		if remoteMax < 255 {
			remoteMax = FallbackRemoteMaxPacket
		}
	}
	report.NegotiatedMaxPkt = remoteMax

	record(PacketTrace{
		Phase:        "CONNECT",
		OpcodeHex:    fmt.Sprintf("0x%02X", OpConnect),
		WireBytes:    len(connectPkt),
		ResponseHex:  fmt.Sprintf("0x%02X", resp[0]),
		ResponseName: StatusName(resp[0]),
		SendMs:       sendMs,
		AckWaitMs:    ackMs,
		Note:         fmt.Sprintf("remote_max_packet=%d (advertised %d)", remoteMax, cfg.LocalMaxPacket),
	})

	if resp[0] != StatusOK {
		report.Error = fmt.Sprintf("OBEX CONNECT rejected: %s", StatusName(resp[0]))
		report.TotalDurationMs = msSince(startAll)
		return report
	}

	// 2. PUT (one or more files if multi_file_session)
	fileCount := 1
	if cfg.Method == MethodMultiFileSession && cfg.MultiFileCount > 1 {
		fileCount = cfg.MultiFileCount
	}

	dataStart := time.Now()
	for fIdx := 1; fIdx <= fileCount; fIdx++ {
		iterName := fileName
		if fileCount > 1 {
			iterName = fmt.Sprintf("%d_%s", fIdx, fileName)
		}
		iterNameBytes := EncodeUTF16BE(iterName, cfg.NameEncoding)

		var typeBytes []byte
		if cfg.TypeHeader != "" {
			typeBytes = []byte(cfg.TypeHeader)
			if cfg.TypeNullTerminated {
				typeBytes = append(typeBytes, 0x00)
			}
		}
		var descBytes []byte
		if cfg.DescriptionHeader != "" {
			descBytes = EncodeUTF16BE(cfg.DescriptionHeader, NameEncodingUTF16BEBOM)
		}

		// Compute first-packet header overhead
		firstOverhead := 3 // opcode + packet length
		if len(iterNameBytes) > 0 {
			firstOverhead += 3 + len(iterNameBytes)
		}
		if cfg.IncludeLengthHeader {
			firstOverhead += 5
		}
		if len(typeBytes) > 0 {
			firstOverhead += 3 + len(typeBytes)
		}
		if len(descBytes) > 0 {
			firstOverhead += 3 + len(descBytes)
		}
		if cfg.EnableSRM {
			firstOverhead += 2 // 1-byte quantity header: HdrSRM (0x97) + 0x01
		}
		firstOverhead += 3 // Body / EndOfBody header

		if firstOverhead >= remoteMax {
			report.Error = fmt.Sprintf("first-packet OBEX headers (%d bytes) exceed phone remoteMaxPacket (%d bytes) — Name/headers too long to fit in a single PUT packet", firstOverhead, remoteMax)
			report.TotalDurationMs = msSince(startAll)
			return report
		}

		if cfg.Method == MethodSinglePacketPutFinal && firstOverhead+len(content) > remoteMax {
			report.Error = fmt.Sprintf("single_packet_put_final failed: headers (%dB) + payload (%dB) = %dB exceeds phone remoteMaxPacket (%dB)", firstOverhead, len(content), firstOverhead+len(content), remoteMax)
			report.TotalDurationMs = msSince(startAll)
			return report
		}

		offset := 0
		isFirst := true
		srmActive := false
		for {
			select {
			case <-ctx.Done():
				report.Error = fmt.Sprintf("transfer canceled: %v", ctx.Err())
				report.TotalDurationMs = msSince(startAll)
				return report
			default:
			}

			overhead := 3 + 3 // opcode+len + body header
			if isFirst {
				overhead = firstOverhead
			}
			bodyBudget := remoteMax - overhead
			if cfg.ChunkSize < bodyBudget {
				bodyBudget = cfg.ChunkSize
			}
			if bodyBudget < 1 {
				bodyBudget = 1
			}
			if report.EffectiveChunkSize == 0 || (!isFirst && bodyBudget > report.EffectiveChunkSize) {
				report.EffectiveChunkSize = bodyBudget
			}

			remaining := len(content) - offset
			chunkLen := bodyBudget
			if remaining < chunkLen {
				chunkLen = remaining
			}
			isLast := (offset + chunkLen) >= len(content)

			opcode := OpPut
			bodyHdr := HdrBody
			phase := "PUT"
			if isLast {
				opcode = OpPutFinal
				bodyHdr = HdrEndOfBody
				phase = "PUT_FINAL"
			}

			pkt := make([]byte, 3, overhead+chunkLen)
			pkt[0] = opcode
			if isFirst {
				if len(iterNameBytes) > 0 {
					pkt = AppendHeader(pkt, HdrName, iterNameBytes)
				}
				if cfg.IncludeLengthHeader {
					declLen := uint32(len(content))
					if cfg.LengthOverride != nil {
						declLen = *cfg.LengthOverride
					}
					pkt = AppendUint32Header(pkt, HdrLength, declLen)
				}
				if len(typeBytes) > 0 {
					pkt = AppendHeader(pkt, HdrType, typeBytes)
				}
				if len(descBytes) > 0 {
					pkt = AppendHeader(pkt, HdrDescription, descBytes)
				}
				if cfg.EnableSRM {
					pkt = AppendByteHeader(pkt, HdrSRM, 0x01)
				}
			}
			pkt = AppendHeader(pkt, bodyHdr, content[offset:offset+chunkLen])
			binary.BigEndian.PutUint16(pkt[1:3], uint16(len(pkt)))

			tW := time.Now()
			if _, err := conn.Write(pkt); err != nil {
				report.Error = fmt.Sprintf("write %s at offset %d failed: %v", phase, offset, err)
				report.TotalDurationMs = msSince(startAll)
				return report
			}
			wMs := msSince(tW)

			// In OBEX 1.2+ Single Response Mode (SRM), once negotiated on the first PUT response,
			// intermediate PUT packets are streamed back-to-back without reading per-packet ACKs.
			// We only read a response on the first PUT (to negotiate SRM) and on PUT_FINAL (to get 0xA0 OK).
			if srmActive && !isLast {
				tpKB := 0.0
				if wMs > 0 && chunkLen > 0 {
					tpKB = (float64(chunkLen) / 1024.0) / (wMs / 1000.0)
				}
				record(PacketTrace{
					Phase:        phase,
					FileIndex:    fIdx,
					OpcodeHex:    fmt.Sprintf("0x%02X", opcode),
					WireBytes:    len(pkt),
					BodyBytes:    chunkLen,
					Offset:       offset,
					TotalBytes:   len(content),
					ResponseHex:  "SRM",
					ResponseName: "SRM streamed (no ACK)",
					SendMs:       wMs,
					AckWaitMs:    0,
					ThroughputKB: round2(tpKB),
					Note:         "SRM active",
				})
				offset += chunkLen
				isFirst = false
				if cfg.InterChunkDelayMs > 0 {
					select {
					case <-ctx.Done():
						report.Error = fmt.Sprintf("transfer canceled during inter-chunk pacing: %v", ctx.Err())
						report.TotalDurationMs = msSince(startAll)
						return report
					case <-time.After(time.Duration(cfg.InterChunkDelayMs) * time.Millisecond):
					}
				}
				continue
			}

			tR := time.Now()
			ack, err := ReadPacket(conn)
			rMs := msSince(tR)
			if err != nil {
				report.Error = fmt.Sprintf("read ACK for %s at offset %d failed: %v", phase, offset, err)
				report.TotalDurationMs = msSince(startAll)
				return report
			}

			if isFirst && fIdx == 1 {
				report.FirstAckWaitMs = rMs
			}

			totalMs := wMs + rMs
			tpKB := 0.0
			if totalMs > 0 && chunkLen > 0 {
				tpKB = (float64(chunkLen) / 1024.0) / (totalMs / 1000.0)
			}

			note := ""
			if isFirst && cfg.EnableSRM && ack[0] == StatusContinue && len(ack) > 3 {
				if ackHdrs, pErr := ParseHeaders(ack, 3); pErr == nil && ackHdrs.SRMEnabled && !ackHdrs.SRMWait {
					srmActive = true
					report.SRMNegotiated = true
					note = "SRM negotiated (0x97=0x01 echoed by phone)"
				} else {
					note = "SRM requested but not echoed by phone (falling back to stop-and-wait)"
				}
			} else if isFirst && cfg.EnableSRM && ack[0] == StatusContinue {
				note = "SRM requested but phone sent 3-byte ACK without 0x97 (stop-and-wait)"
			}
			if isFirst && rMs > 1000 {
				if note != "" {
					note += "; "
				}
				note += "phone paused before ACK (likely user Accept prompt)"
			}

			record(PacketTrace{
				Phase:        phase,
				FileIndex:    fIdx,
				OpcodeHex:    fmt.Sprintf("0x%02X", opcode),
				WireBytes:    len(pkt),
				BodyBytes:    chunkLen,
				Offset:       offset,
				TotalBytes:   len(content),
				ResponseHex:  fmt.Sprintf("0x%02X", ack[0]),
				ResponseName: StatusName(ack[0]),
				SendMs:       wMs,
				AckWaitMs:    rMs,
				ThroughputKB: round2(tpKB),
				Note:         note,
			})

			if ack[0] != StatusContinue && ack[0] != StatusOK {
				report.Error = fmt.Sprintf("phone rejected chunk (%s) at offset %d/%d", StatusName(ack[0]), offset, len(content))
				report.TotalDurationMs = msSince(startAll)
				report.PacketCount = len(report.Packets)
				return report
			}

			offset += chunkLen
			isFirst = false

			if isLast {
				break
			}
			if cfg.InterChunkDelayMs > 0 {
				select {
				case <-ctx.Done():
					report.Error = fmt.Sprintf("transfer canceled during inter-chunk pacing: %v", ctx.Err())
					report.TotalDurationMs = msSince(startAll)
					return report
				case <-time.After(time.Duration(cfg.InterChunkDelayMs) * time.Millisecond):
				}
			}
		}
	}
	dataDurMs := msSince(dataStart)

	// 3. Best-effort OBEX DISCONNECT
	if cfg.SendDisconnect {
		disc := BuildDisconnectPacket()
		tD := time.Now()
		_, wErr := conn.Write(disc)
		wMs := msSince(tD)
		if wErr == nil {
			tR := time.Now()
			dResp, rErr := ReadPacket(conn)
			rMs := msSince(tR)
			respHex, respName := "EOF", "closed"
			if rErr == nil && len(dResp) > 0 {
				respHex = fmt.Sprintf("0x%02X", dResp[0])
				respName = StatusName(dResp[0])
			}
			record(PacketTrace{
				Phase:        "DISCONNECT",
				OpcodeHex:    fmt.Sprintf("0x%02X", OpDisconnect),
				WireBytes:    len(disc),
				ResponseHex:  respHex,
				ResponseName: respName,
				SendMs:       wMs,
				AckWaitMs:    rMs,
			})
		}
	}

	report.Success = true
	report.TotalDurationMs = msSince(startAll)
	report.PacketCount = len(report.Packets)
	if report.TotalDurationMs > 0 && len(content) > 0 {
		report.AvgThroughputKB = round2((float64(len(content)*fileCount) / 1024.0) / (report.TotalDurationMs / 1000.0))
	}
	if dataDurMs > 0 && len(content) > 0 {
		report.DataThroughputKB = round2((float64(len(content)*fileCount) / 1024.0) / (dataDurMs / 1000.0))
	}
	return report
}

// Ping executes a zero-file OBEX CONNECT -> DISCONNECT handshake to verify the phone's
// Bluetooth OBEX stack is alive and responsive (without writing anything to phone storage).
func Ping(conn io.ReadWriteCloser) (latencyMs float64, remoteMax int, err error) {
	start := time.Now()
	connectPkt := BuildConnectPacket(DefaultVersion, DefaultFlags, DefaultLocalMaxPacket)
	if _, err := conn.Write(connectPkt); err != nil {
		return msSince(start), 0, fmt.Errorf("write CONNECT failed: %w", err)
	}
	resp, err := ReadPacket(conn)
	if err != nil {
		return msSince(start), 0, fmt.Errorf("read CONNECT response failed: %w", err)
	}
	if len(resp) < 3 || resp[0] != StatusOK {
		code := byte(0)
		if len(resp) > 0 {
			code = resp[0]
		}
		return msSince(start), 0, fmt.Errorf("OBEX CONNECT rejected: %s", StatusName(code))
	}
	if len(resp) >= 7 {
		remoteMax = int(binary.BigEndian.Uint16(resp[5:7]))
	}
	// Best-effort clean DISCONNECT
	_, _ = conn.Write(BuildDisconnectPacket())
	_, _ = ReadPacket(conn)
	return msSince(start), remoteMax, nil
}

// Receive handles a single inbound OBEX Object Push session (Phone -> PC).
// Mirrors btserver's ReceiveObjectPush, capturing full packet telemetry and headers.
func Receive(conn io.ReadWriteCloser, remoteMAC string, localMaxPacket int) (InboundFile, []byte, error) {
	if localMaxPacket <= 0 {
		localMaxPacket = DefaultLocalMaxPacket
	}
	start := time.Now()
	rec := InboundFile{
		ID:          fmt.Sprintf("in-%d", time.Now().UnixMilli()),
		ReceivedAt:  time.Now().UTC().Format(time.RFC3339),
		RemoteMAC:   remoteMAC,
		HeadersSeen: map[string]string{},
		Packets:     make([]PacketTrace, 0, 8),
	}

	var payload []byte
	putDone := false
	pktIdx := 0

	for {
		tRead := time.Now()
		pkt, err := ReadPacket(conn)
		readMs := msSince(tRead)
		if err != nil {
			if err == io.EOF && putDone {
				break
			}
			return rec, payload, err
		}
		pktIdx++
		op := pkt[0]

		switch op {
		case OpConnect:
			if len(pkt) >= 7 {
				rec.RemoteMaxPkt = int(binary.BigEndian.Uint16(pkt[5:7]))
			}
			resp := BuildConnectResponse(StatusOK, DefaultVersion, DefaultFlags, localMaxPacket)
			_, _ = conn.Write(resp)
			rec.Packets = append(rec.Packets, PacketTrace{
				Index:        pktIdx,
				Phase:        "CONNECT",
				OpcodeHex:    "0x80",
				WireBytes:    len(pkt),
				ResponseHex:  "0xA0",
				ResponseName: StatusName(StatusOK),
				AckWaitMs:    readMs,
				Timestamp:    time.Now().UTC().Format(time.RFC3339Nano),
			})

		case OpPut, OpPutFinal:
			if putDone {
				_, _ = conn.Write(BuildSimpleResponse(StatusForbidden))
				continue
			}
			hdrs, err := ParseHeaders(pkt, 3)
			if err != nil {
				_, _ = conn.Write(BuildSimpleResponse(StatusBadRequest))
				return rec, payload, err
			}
			if hdrs.HasName {
				rec.RawName = hdrs.Name
			}
			if hdrs.Length != nil {
				rec.DeclaredLen = hdrs.Length
			}
			if hdrs.Type != "" {
				rec.TypeHeader = hdrs.Type
			}
			for k, v := range hdrs.AllHeaderInfo {
				rec.HeadersSeen[k] = v
			}

			bodyChunk := 0
			if len(hdrs.Body) > 0 {
				payload = append(payload, hdrs.Body...)
				bodyChunk += len(hdrs.Body)
			}
			if len(hdrs.EndOfBody) > 0 {
				payload = append(payload, hdrs.EndOfBody...)
				bodyChunk += len(hdrs.EndOfBody)
			}

			status := StatusContinue
			phase := "PUT"
			if op == OpPutFinal || hdrs.HasEndOfBody {
				status = StatusOK
				phase = "PUT_FINAL"
				putDone = true
			}
			_, _ = conn.Write(BuildSimpleResponse(status))
			rec.Packets = append(rec.Packets, PacketTrace{
				Index:        pktIdx,
				Phase:        phase,
				OpcodeHex:    fmt.Sprintf("0x%02X", op),
				WireBytes:    len(pkt),
				BodyBytes:    bodyChunk,
				Offset:       len(payload) - bodyChunk,
				ResponseHex:  fmt.Sprintf("0x%02X", status),
				ResponseName: StatusName(status),
				AckWaitMs:    readMs,
				Timestamp:    time.Now().UTC().Format(time.RFC3339Nano),
			})

		case OpDisconnect:
			_, _ = conn.Write(BuildSimpleResponse(StatusOK))
			rec.Packets = append(rec.Packets, PacketTrace{
				Index:        pktIdx,
				Phase:        "DISCONNECT",
				OpcodeHex:    "0x81",
				WireBytes:    len(pkt),
				ResponseHex:  "0xA0",
				ResponseName: StatusName(StatusOK),
				AckWaitMs:    readMs,
				Timestamp:    time.Now().UTC().Format(time.RFC3339Nano),
			})
			rec.SafeName = SafeFilename(rec.RawName)
			rec.Size = len(payload)
			rec.PacketCount = len(rec.Packets)
			rec.DurationMs = msSince(start)
			return rec, payload, nil

		default:
			_, _ = conn.Write(BuildSimpleResponse(StatusNotImplemented))
		}
	}

	rec.SafeName = SafeFilename(rec.RawName)
	rec.Size = len(payload)
	rec.PacketCount = len(rec.Packets)
	rec.DurationMs = msSince(start)
	return rec, payload, nil
}

func msSince(t time.Time) float64 {
	return round2(float64(time.Since(t).Microseconds()) / 1000.0)
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100.0
}
