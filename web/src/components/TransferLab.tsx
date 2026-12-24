import React, { useRef, useState } from "react";
import {
  Send,
  RotateCcw,
  Square,
  Upload,
  Radio,
  AlertTriangle,
  CheckCircle2,
  XCircle,
  Download,
} from "lucide-react";
import { api } from "../api";
import type {
  ActiveTransferStatus,
  DeviceInfo,
  ExperimentRecord,
  InboundFile,
  NameEncoding,
  PacketTrace,
  SendConfig,
  SendMethod,
} from "../types";

interface Props {
  config: SendConfig;
  defaults: SendConfig;
  devices: DeviceInfo[];
  targetMAC: string;
  onSelectTarget: (mac: string) => void;
  onConfigChange: (cfg: SendConfig) => void;
  activeTransfer: ActiveTransferStatus;
  livePackets: PacketTrace[];
  lastExperiment: ExperimentRecord | null;
  receiverRunning: boolean;
  inboundFiles: InboundFile[];
  onError: (msg: string) => void;
}

const PRESETS = [
  { id: "nokia_jpg", label: "Nokia 240×320 JPEG (~6 KB)" },
  { id: "prompt_0b", label: "0-Byte Prompt Probe (Name test)" },
  { id: "text_1kb", label: "Plain Text (1 KB)" },
  { id: "bin_100kb", label: "Chunk Stress Test (100 KB)" },
  { id: "bin_1mb", label: "Large Transfer (1 MB)" },
  { id: "bin_5mb", label: "Heavy Transfer (5 MB)" },
  { id: "custom_bytes", label: "Custom Size Binary..." },
];

export const TransferLab: React.FC<Props> = ({
  config,
  defaults,
  devices,
  targetMAC,
  onSelectTarget,
  onConfigChange,
  activeTransfer,
  livePackets,
  lastExperiment,
  receiverRunning,
  inboundFiles,
  onError,
}) => {
  const [sourceMode, setSourceMode] = useState<"preset" | "file">("preset");
  const [preset, setPreset] = useState("nokia_jpg");
  const [customBytes, setCustomBytes] = useState(32768);
  const [pickedFile, setPickedFile] = useState<{ name: string; size: number; b64: string } | null>(null);
  const [label, setLabel] = useState("");
  const [sending, setSending] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const effectiveName =
    config.name_override?.trim() ||
    (sourceMode === "file" && pickedFile ? pickedFile.name : preset + ".bin");

  // Compute exact UTF-16BE wire byte size of Name header for live limit preview
  const nameWireBytes = (() => {
    if (config.name_encoding === "omit") return 0;
    const base = effectiveName.length * 2;
    const bom = config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_nul" ? 2 : 0;
    const nul = config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_bom" ? 2 : 0;
    return base + bom + nul;
  })();

  const handleFilePick = (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f) return;
    const reader = new FileReader();
    reader.onload = () => {
      const b64 = typeof reader.result === "string" ? reader.result : "";
      setPickedFile({ name: f.name, size: f.size, b64 });
      setSourceMode("file");
    };
    reader.readAsDataURL(f);
  };

  const patch = (partial: Partial<SendConfig>) => {
    const next = { ...config, ...partial };
    onConfigChange(next);
  };

  const handleResetDefaults = async () => {
    try {
      const reset = await api.resetDefaults();
      onConfigChange(reset);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleSend = async () => {
    if (!targetMAC.trim()) {
      onError("Select or enter a target phone MAC address first.");
      return;
    }
    setSending(true);
    try {
      const payload: Record<string, unknown> = {
        target_mac: targetMAC.trim(),
        config,
        label: label.trim() || undefined,
        intent: "Manual UI OBEX transfer experiment",
      };
      if (sourceMode === "file" && pickedFile) {
        payload.file_name = pickedFile.name;
        payload.content_base64 = pickedFile.b64;
      } else {
        payload.synthetic_preset = preset;
        if (preset === "custom_bytes") {
          payload.synthetic_bytes = customBytes;
        }
      }
      await api.sendFile(payload);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setSending(false);
    }
  };

  const toggleReceiver = async () => {
    try {
      if (receiverRunning) {
        await api.stopReceiver();
      } else {
        await api.startReceiver();
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const packetsToShow = activeTransfer.active
    ? livePackets
    : lastExperiment?.report.packets ?? livePackets;

  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
      {/* Left: Controls */}
      <div className="xl:col-span-5 space-y-4">
        {/* Target & Payload */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
              1. Target Phone & Payload
            </h2>
            <button
              onClick={handleResetDefaults}
              className="inline-flex items-center gap-1.5 text-xs px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-slate-200 border border-slate-700"
              title="Restore exact btserver production defaults (8192B chunk, 30ms delay, 2500ms settle, UTF-16BE BOM, Length header)"
            >
              <RotateCcw className="w-3.5 h-3.5" />
              btserver Defaults
            </button>
          </div>

          <div className="space-y-2">
            <label className="block text-xs text-slate-400">Target Phone MAC (Paired Classic Device)</label>
            <div className="flex gap-2">
              <input
                value={targetMAC}
                onChange={(e) => onSelectTarget(e.target.value)}
                placeholder="AA:BB:CC:DD:EE:FF"
                className="flex-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono focus:outline-none focus:border-sky-500"
              />
              {devices.length > 0 && (
                <select
                  value={targetMAC}
                  onChange={(e) => onSelectTarget(e.target.value)}
                  className="rounded-lg bg-slate-950 border border-slate-700 px-2 py-1.5 text-xs text-slate-200 max-w-[180px]"
                >
                  <option value="">Select device...</option>
                  {devices.map((d) => (
                    <option key={d.address} value={d.address}>
                      {d.name || d.address} ({d.address})
                    </option>
                  ))}
                </select>
              )}
            </div>
          </div>

          <div className="flex gap-2 pt-1">
            <button
              onClick={() => setSourceMode("preset")}
              className={`flex-1 py-1.5 text-xs font-medium rounded-lg border ${
                sourceMode === "preset"
                  ? "bg-sky-500/20 border-sky-500 text-sky-300"
                  : "bg-slate-950 border-slate-800 text-slate-400"
              }`}
            >
              Synthetic Test Payload
            </button>
            <button
              onClick={() => fileInputRef.current?.click()}
              className={`flex-1 py-1.5 text-xs font-medium rounded-lg border inline-flex items-center justify-center gap-1.5 ${
                sourceMode === "file"
                  ? "bg-sky-500/20 border-sky-500 text-sky-300"
                  : "bg-slate-950 border-slate-800 text-slate-400"
              }`}
            >
              <Upload className="w-3.5 h-3.5" />
              {pickedFile ? `${pickedFile.name} (${(pickedFile.size / 1024).toFixed(1)} KB)` : "Pick Local File"}
            </button>
            <input ref={fileInputRef} type="file" className="hidden" onChange={handleFilePick} />
          </div>

          {sourceMode === "preset" && (
            <div className="grid grid-cols-2 gap-2">
              <select
                value={preset}
                onChange={(e) => setPreset(e.target.value)}
                className="col-span-2 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm"
              >
                {PRESETS.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.label}
                  </option>
                ))}
              </select>
              {preset === "custom_bytes" && (
                <div className="col-span-2">
                  <label className="text-xs text-slate-400">Exact Size (bytes)</label>
                  <input
                    type="number"
                    min={0}
                    max={52428800}
                    value={customBytes}
                    onChange={(e) => setCustomBytes(Number(e.target.value))}
                    className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
                  />
                </div>
              )}
            </div>
          )}
        </section>

        {/* OBEX Framing & Chunking */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
            2. OBEX OPP Method & Chunk Pacing
          </h2>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Transfer Method</label>
            <select
              value={config.method}
              onChange={(e) => patch({ method: e.target.value as SendMethod })}
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm"
            >
              <option value="chunked_paced">Chunked & Paced (btserver default)</option>
              <option value="single_shot_unpaced">Unpaced Blast (0ms delay — overrun stress test)</option>
              <option value="single_packet_put_final">Single-Packet PUT-Final (no chunking)</option>
              <option value="multi_file_session">Multi-File Single Session (test connection reuse)</option>
              <option value="prompt_only_probe">Prompt-Only Probe (0-byte Name display test)</option>
            </select>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs text-slate-400">
                Chunk Size (B) <span className="text-slate-500">def {defaults.chunk_size}</span>
              </label>
              <input
                type="number"
                value={config.chunk_size}
                onChange={(e) => patch({ chunk_size: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400">
                Inter-Chunk Delay (ms) <span className="text-slate-500">def {defaults.inter_chunk_delay_ms}</span>
              </label>
              <input
                type="number"
                value={config.inter_chunk_delay_ms}
                disabled={config.method === "single_shot_unpaced"}
                onChange={(e) => patch({ inter_chunk_delay_ms: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono disabled:opacity-40"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400">
                Pre-Send Settle (ms) <span className="text-slate-500">def {defaults.pre_send_delay_ms}</span>
              </label>
              <input
                type="number"
                value={config.pre_send_delay_ms}
                onChange={(e) => patch({ pre_send_delay_ms: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400">
                Local Max Packet (B) <span className="text-slate-500">def {defaults.local_max_packet}</span>
              </label>
              <input
                type="number"
                value={config.local_max_packet}
                onChange={(e) => patch({ local_max_packet: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400">RFCOMM Channel (0 = SDP OPP)</label>
              <input
                type="number"
                min={0}
                max={30}
                value={config.rfcomm_channel ?? 0}
                onChange={(e) => patch({ rfcomm_channel: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400">Retries (btserver prod: 6)</label>
              <input
                type="number"
                min={1}
                max={10}
                value={config.max_retries}
                onChange={(e) => patch({ max_retries: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
          </div>

          {config.method === "multi_file_session" && (
            <div>
              <label className="block text-xs text-slate-400">Files per OBEX CONNECT Session</label>
              <input
                type="number"
                min={2}
                max={10}
                value={config.multi_file_count ?? 2}
                onChange={(e) => patch({ multi_file_count: Number(e.target.value) })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-sm font-mono"
              />
            </div>
          )}
        </section>

        {/* Filename & Header Limits */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
            3. Presented Filename & OBEX Headers
          </h2>

          <div>
            <div className="flex justify-between text-xs">
              <label className="text-slate-400">Filename Override (shown on phone prompt)</label>
              <span className={effectiveName.length > 40 ? "text-amber-400" : "text-slate-500"}>
                {effectiveName.length} chars · {nameWireBytes}B wire
              </span>
            </div>
            <input
              value={config.name_override ?? ""}
              onChange={(e) => patch({ name_override: e.target.value })}
              placeholder='Verbatim UTF-16BE (e.g. "שלום.jpg" or "Line1\nLine2")'
              className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
            />
            {effectiveName.length > 40 && (
              <p className="mt-1 text-xs text-amber-400 flex items-center gap-1">
                <AlertTriangle className="w-3.5 h-3.5" />
                Exceeds btserver&apos;s 40-char Nokia stability cap — good for limit testing!
              </p>
            )}
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs text-slate-400">Name (0x01) Encoding</label>
              <select
                value={config.name_encoding}
                onChange={(e) => patch({ name_encoding: e.target.value as NameEncoding })}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-xs"
              >
                <option value="utf16be_bom">UTF-16BE + BOM + NUL (btserver def)</option>
                <option value="utf16be_no_bom">UTF-16BE NO BOM (Hebrew bug test)</option>
                <option value="utf16be_no_nul">UTF-16BE BOM, NO NUL</option>
                <option value="omit">Omit Name Header</option>
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400">MIME Type (0x42, opt)</label>
              <input
                value={config.type_header ?? ""}
                onChange={(e) => patch({ type_header: e.target.value })}
                placeholder="omit (default) or image/jpeg"
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
          </div>

          <div className="flex flex-wrap gap-4 pt-1 text-xs text-slate-300">
            <label className="inline-flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={config.include_length_header}
                onChange={(e) => patch({ include_length_header: e.target.checked })}
                className="accent-sky-500"
              />
              Length (0xC3) Header
            </label>
            <label className="inline-flex items-center gap-2 cursor-pointer">
              <input
                type="checkbox"
                checked={config.send_disconnect}
                onChange={(e) => patch({ send_disconnect: e.target.checked })}
                className="accent-sky-500"
              />
              Send DISCONNECT (0x81)
            </label>
          </div>

          <div className="flex gap-2 pt-2">
            <input
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="Optional experiment label..."
              className="flex-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs"
            />
            {activeTransfer.active ? (
              <button
                onClick={() => api.abortTransfer()}
                className="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-sm font-semibold inline-flex items-center gap-2"
              >
                <Square className="w-4 h-4" /> Abort
              </button>
            ) : (
              <button
                disabled={sending}
                onClick={handleSend}
                className="px-5 py-2 rounded-lg bg-sky-500 hover:bg-sky-400 disabled:opacity-50 text-slate-950 text-sm font-semibold inline-flex items-center gap-2"
              >
                <Send className="w-4 h-4" />
                {sending ? "Sending..." : "Push to Phone"}
              </button>
            )}
          </div>
        </section>
      </div>

      {/* Right: Live Wire Trace & Inbound Receiver */}
      <div className="xl:col-span-7 space-y-4">
        {/* Summary & Live Progress */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
              Live OBEX Wire Trace
            </h2>
            {lastExperiment && !activeTransfer.active && (
              <span
                className={`inline-flex items-center gap-1.5 text-xs font-medium px-2.5 py-0.5 rounded-full ${
                  lastExperiment.report.success
                    ? "bg-emerald-500/15 text-emerald-300 border border-emerald-500/30"
                    : "bg-rose-500/15 text-rose-300 border border-rose-500/30"
                }`}
              >
                {lastExperiment.report.success ? (
                  <CheckCircle2 className="w-3.5 h-3.5" />
                ) : (
                  <XCircle className="w-3.5 h-3.5" />
                )}
                {lastExperiment.report.success
                  ? `${lastExperiment.report.avg_throughput_kbps} KB/s · ${Math.round(
                      lastExperiment.report.total_duration_ms
                    )}ms · Phone MaxPkt ${lastExperiment.report.negotiated_max_packet}B`
                  : lastExperiment.report.error}
              </span>
            )}
          </div>

          {activeTransfer.active && (
            <div className="rounded-lg bg-sky-950/50 border border-sky-500/40 p-3 space-y-2">
              <div className="flex justify-between text-xs">
                <span className="text-sky-300 font-medium">
                  [{activeTransfer.actor || "user"}] Pushing {activeTransfer.file_name} → {activeTransfer.target_mac}
                </span>
                <span className="font-mono text-sky-200">
                  {activeTransfer.bytes_sent} / {activeTransfer.total_bytes} B
                </span>
              </div>
              <div className="w-full h-2 bg-slate-900 rounded-full overflow-hidden">
                <div
                  className="h-full bg-sky-400 transition-all"
                  style={{
                    width: `${
                      activeTransfer.total_bytes > 0
                        ? Math.min(100, (activeTransfer.bytes_sent / activeTransfer.total_bytes) * 100)
                        : 100
                    }%`,
                  }}
                />
              </div>
              <p className="text-xs text-slate-300 font-mono">{activeTransfer.last_status}</p>
            </div>
          )}

          <div className="overflow-x-auto max-h-[380px] overflow-y-auto rounded-lg border border-slate-800">
            <table className="w-full text-xs text-left font-mono">
              <thead className="bg-slate-950 text-slate-400 sticky top-0">
                <tr>
                  <th className="px-2.5 py-2">#</th>
                  <th className="px-2.5 py-2">Phase</th>
                  <th className="px-2.5 py-2">Wire</th>
                  <th className="px-2.5 py-2">Body</th>
                  <th className="px-2.5 py-2">Phone ACK</th>
                  <th className="px-2.5 py-2">ACK Wait</th>
                  <th className="px-2.5 py-2">Speed</th>
                  <th className="px-2.5 py-2">Note</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {packetsToShow.length === 0 ? (
                  <tr>
                    <td colSpan={8} className="px-3 py-8 text-center text-slate-500 font-sans">
                      Run a transfer (or let an IronHost agent run <code className="text-sky-400">btstudio send</code>) to inspect every OBEX packet live.
                    </td>
                  </tr>
                ) : (
                  packetsToShow.map((p) => (
                    <tr key={`${p.index}-${p.timestamp}`} className="hover:bg-slate-800/40">
                      <td className="px-2.5 py-1.5 text-slate-500">{p.index}</td>
                      <td className="px-2.5 py-1.5 text-sky-300 font-semibold">{p.phase}</td>
                      <td className="px-2.5 py-1.5">{p.wire_bytes}B</td>
                      <td className="px-2.5 py-1.5">{p.body_bytes}B</td>
                      <td
                        className={`px-2.5 py-1.5 ${
                          p.response_hex === "0x90" || p.response_hex === "0xA0"
                            ? "text-emerald-400"
                            : "text-rose-400"
                        }`}
                      >
                        {p.response_name}
                      </td>
                      <td className={`px-2.5 py-1.5 ${p.ack_wait_ms > 1000 ? "text-amber-300 font-semibold" : ""}`}>
                        {p.ack_wait_ms.toFixed(1)}ms
                      </td>
                      <td className="px-2.5 py-1.5 text-slate-300">
                        {p.throughput_kbps > 0 ? `${p.throughput_kbps} KB/s` : "—"}
                      </td>
                      <td className="px-2.5 py-1.5 text-slate-400 font-sans">{p.note || ""}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </section>

        {/* Inbound OBEX OPP Receiver (Phone -> PC) */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <div>
              <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400 flex items-center gap-2">
                <Download className="w-4 h-4" />
                Inbound OBEX OPP Receiver (Phone → PC, UUID 0x1105)
              </h2>
              <p className="text-xs text-slate-400 mt-0.5">
                Inspect exact OBEX headers, filename encoding, and max packet size sent by the Nokia phone.
              </p>
            </div>
            <button
              onClick={toggleReceiver}
              className={`px-3 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 ${
                receiverRunning
                  ? "bg-emerald-500/20 text-emerald-300 border border-emerald-500/40"
                  : "bg-slate-800 hover:bg-slate-700 text-slate-200 border border-slate-700"
              }`}
            >
              <Radio className={`w-3.5 h-3.5 ${receiverRunning ? "animate-pulse" : ""}`} />
              {receiverRunning ? "Listening (Stop)" : "Start OPP Listener"}
            </button>
          </div>

          {inboundFiles.length === 0 ? (
            <p className="text-xs text-slate-500 py-2">
              No inbound pushes received yet. Start the listener and use &ldquo;Send via Bluetooth&rdquo; on the Nokia phone.
            </p>
          ) : (
            <div className="space-y-2 max-h-48 overflow-y-auto">
              {inboundFiles.map((f) => (
                <div key={f.id} className="rounded-lg bg-slate-950 border border-slate-800 p-2.5 text-xs space-y-1">
                  <div className="flex justify-between font-mono">
                    <span className="text-emerald-300 font-semibold">{f.raw_name || f.safe_name}</span>
                    <span className="text-slate-400">
                      {f.size}B · {f.packet_count} pkts · Phone MaxPkt {f.remote_max_packet}B · from {f.remote_mac}
                    </span>
                  </div>
                  <div className="flex flex-wrap gap-2 text-[11px] text-slate-400">
                    {Object.entries(f.headers_seen || {}).map(([k, v]) => (
                      <span key={k} className="px-1.5 py-0.5 rounded bg-slate-900 border border-slate-800">
                        {k}: {v}
                      </span>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
};
