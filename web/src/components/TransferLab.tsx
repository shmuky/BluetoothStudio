import React, { useMemo, useRef, useState } from "react";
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
  SlidersHorizontal,
  ChevronDown,
  ChevronUp,
  Zap,
  ShieldCheck,
  Smartphone,
  Languages,
  Layers,
  MessageSquare,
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
  he: boolean;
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

const SYNTH_PRESETS = [
  { id: "nokia_jpg", label: "Nokia 240×320 JPEG (~6 KB)", size: 6200 },
  { id: "prompt_0b", label: "0-Byte Prompt Probe (Name test)", size: 0 },
  { id: "text_1kb", label: "Plain Text (1 KB)", size: 1024 },
  { id: "bin_100kb", label: "Chunk Stress Test (100 KB)", size: 102400 },
  { id: "bin_1mb", label: "Large Transfer (1 MB)", size: 1048576 },
  { id: "bin_5mb", label: "Heavy Transfer (5 MB)", size: 5242880 },
  { id: "custom_bytes", label: "Custom Size Binary...", size: 32768 },
];

const CHUNK_CHIPS = [256, 1024, 4096, 8192, 16384, 32768];
const DELAY_CHIPS = [0, 10, 30, 60, 100];

export const TransferLab: React.FC<Props> = ({
  he,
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
  const [showExpert, setShowExpert] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const effectiveName =
    config.name_override?.trim() ||
    (sourceMode === "file" && pickedFile ? pickedFile.name : preset === "nokia_jpg" ? "nokia_240x320.jpg" : preset === "prompt_0b" ? "Hello Nokia" : preset + ".bin");

  const effectiveSize =
    sourceMode === "file" && pickedFile
      ? pickedFile.size
      : preset === "custom_bytes"
      ? customBytes
      : SYNTH_PRESETS.find((p) => p.id === preset)?.size ?? 0;

  const hasHebrew = /[\u0590-\u05FF]/.test(effectiveName);

  const nameWireBytes = useMemo(() => {
    if (config.name_encoding === "omit") return 0;
    const base = effectiveName.length * 2;
    const bom = config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_nul" ? 2 : 0;
    const nul = config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_bom" ? 2 : 0;
    return base + bom + nul;
  }, [effectiveName, config.name_encoding]);

  const nameHexPreview = useMemo(() => {
    if (config.name_encoding === "omit") return "(Name header omitted)";
    const bytes: number[] = [];
    if (config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_nul") {
      bytes.push(0xfe, 0xff);
    }
    const sample = effectiveName.slice(0, 12);
    for (let i = 0; i < sample.length; i++) {
      const code = sample.charCodeAt(i);
      bytes.push((code >> 8) & 0xff, code & 0xff);
    }
    if (config.name_encoding === "utf16be_bom" || config.name_encoding === "utf16be_no_bom") {
      bytes.push(0x00, 0x00);
    }
    return (
      bytes
        .slice(0, 24)
        .map((b) => b.toString(16).toUpperCase().padStart(2, "0"))
        .join(" ") + (effectiveName.length > 12 ? " …" : "")
    );
  }, [effectiveName, config.name_encoding]);

  const patch = (partial: Partial<SendConfig>) => onConfigChange({ ...config, ...partial });

  const applyQuickExperiment = (id: string) => {
    if (id === "safe") {
      onConfigChange({ ...defaults });
      setPreset("nokia_jpg");
      setSourceMode("preset");
      setLabel("Nokia Safe Baseline (btserver)");
    } else if (id === "stress") {
      onConfigChange({ ...defaults, method: "single_shot_unpaced", inter_chunk_delay_ms: 0, chunk_size: 8192 });
      setPreset("bin_100kb");
      setSourceMode("preset");
      setLabel("0ms Unpaced Overrun Test");
    } else if (id === "hebrew_bom") {
      onConfigChange({ ...defaults, name_override: "שלום_נוקיה.jpg", name_encoding: "utf16be_bom" });
      setPreset("nokia_jpg");
      setSourceMode("preset");
      setLabel("Hebrew UTF-16BE + BOM Test");
    } else if (id === "prompt") {
      onConfigChange({ ...defaults, method: "prompt_only_probe", name_override: "Hello from\nBluetooth Studio!" });
      setPreset("prompt_0b");
      setSourceMode("preset");
      setLabel("Accept-Prompt Screen Probe");
    } else if (id === "multi") {
      onConfigChange({ ...defaults, method: "multi_file_session", multi_file_count: 2 });
      setPreset("nokia_jpg");
      setSourceMode("preset");
      setLabel("Multi-File Session Probe (2x)");
    }
  };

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
      onError(he ? "בחר או הזן כתובת MAC של טלפון יעד תחילה." : "Select or enter a target phone MAC address first.");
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
        if (preset === "custom_bytes") payload.synthetic_bytes = customBytes;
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
      if (receiverRunning) await api.stopReceiver();
      else await api.startReceiver();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const packetsToShow = activeTransfer.active
    ? livePackets
    : lastExperiment?.report.packets ?? livePackets;

  const maxAckMs = Math.max(10, ...packetsToShow.map((p) => p.ack_wait_ms || 0));

  return (
    <div className="space-y-5">
      {/* 1. One-Click Experiment Presets Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-2.5">
        {[
          { id: "safe", title: he ? "בסיס בטוח (btserver)" : "Nokia Safe Baseline", sub: "8KB · 30ms · BOM", icon: ShieldCheck },
          { id: "stress", title: he ? "מבחן עומס 0ms" : "0ms Speed Stress", sub: "Unpaced overrun test", icon: Zap },
          { id: "hebrew_bom", title: he ? "בדיקת עברית + BOM" : "Hebrew BOM Test", sub: "שלום_נוקיה.jpg", icon: Languages },
          { id: "prompt", title: he ? "בדיקת מסך קבלה" : "Accept-Prompt Probe", sub: "0B · Multi-line Name", icon: MessageSquare },
          { id: "multi", title: he ? "סשן מרובה קבצים" : "Multi-File Session", sub: "2 PUTs / 1 CONNECT", icon: Layers },
        ].map((card) => {
          const Icon = card.icon;
          return (
            <button
              key={card.id}
              onClick={() => applyQuickExperiment(card.id)}
              className="studio-card p-3 text-start hover:border-[var(--accent)] transition-all group cursor-pointer"
            >
              <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text)] group-hover:text-[var(--accent)]">
                <Icon className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" />
                <span className="truncate">{card.title}</span>
              </div>
              <div className="text-[11px] font-mono text-[var(--text-4)] mt-1 truncate">{card.sub}</div>
            </button>
          );
        })}
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        {/* Left: Payload, Nokia Screen Preview & Wire Knobs */}
        <div className="xl:col-span-5 space-y-4">
          {/* Target + Payload + Send CTA */}
          <section className="studio-card p-4 space-y-3.5">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                {he ? "יעד וקובץ לשליחה" : "Target Phone & Payload"}
              </h2>
              <button
                onClick={handleResetDefaults}
                className="inline-flex items-center gap-1.5 text-[11px] px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] border border-[var(--border)] cursor-pointer"
              >
                <RotateCcw className="w-3 h-3" />
                {he ? "ברירת מחדל btserver" : "btserver Defaults"}
              </button>
            </div>

            <div className="flex gap-2">
              <input
                value={targetMAC}
                onChange={(e) => onSelectTarget(e.target.value)}
                placeholder="AA:BB:CC:DD:EE:FF"
                className="studio-input flex-1 px-3 py-2 text-xs font-mono"
                dir="ltr"
              />
              {devices.length > 0 && (
                <select
                  value={targetMAC}
                  onChange={(e) => onSelectTarget(e.target.value)}
                  className="studio-input px-2.5 py-2 text-xs max-w-[180px]"
                >
                  <option value="">{he ? "בחר טלפון..." : "Pick phone..."}</option>
                  {devices.map((d) => (
                    <option key={d.address} value={d.address}>
                      {d.is_likely_dumb_phone ? "📱 " : ""}
                      {d.name || d.address}
                    </option>
                  ))}
                </select>
              )}
            </div>

            <div className="grid grid-cols-2 gap-2">
              <button
                onClick={() => setSourceMode("preset")}
                className={`py-2 text-xs font-medium rounded-lg border cursor-pointer transition ${
                  sourceMode === "preset"
                    ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                    : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                }`}
              >
                {he ? "קובץ ניסוי מובנה" : "Synthetic Test File"}
              </button>
              <button
                onClick={() => fileInputRef.current?.click()}
                className={`py-2 text-xs font-medium rounded-lg border inline-flex items-center justify-center gap-1.5 cursor-pointer transition truncate px-2 ${
                  sourceMode === "file"
                    ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                    : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                }`}
              >
                <Upload className="w-3.5 h-3.5 shrink-0" />
                <span className="truncate">
                  {pickedFile ? `${pickedFile.name}` : he ? "בחר קובץ מהמחשב" : "Pick Local File"}
                </span>
              </button>
              <input ref={fileInputRef} type="file" className="hidden" onChange={handleFilePick} />
            </div>

            {sourceMode === "preset" && (
              <div className="space-y-2">
                <select
                  value={preset}
                  onChange={(e) => setPreset(e.target.value)}
                  className="studio-input w-full px-3 py-2 text-xs"
                >
                  {SYNTH_PRESETS.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.label}
                    </option>
                  ))}
                </select>
                {preset === "custom_bytes" && (
                  <input
                    type="number"
                    min={0}
                    max={52428800}
                    value={customBytes}
                    onChange={(e) => setCustomBytes(Number(e.target.value))}
                    className="studio-input w-full px-3 py-1.5 text-xs font-mono"
                    placeholder="Exact size in bytes"
                  />
                )}
              </div>
            )}

            {/* Quick Chunk & Pacing Chips */}
            <div className="grid grid-cols-2 gap-3 pt-1">
              <div className="space-y-1.5">
                <div className="flex justify-between text-[11px] text-[var(--text-3)]">
                  <span>{he ? "גודל נתח (Chunk)" : "Chunk Size"}</span>
                  <span className="font-mono text-[var(--text)]">{config.chunk_size} B</span>
                </div>
                <div className="flex flex-wrap gap-1">
                  {CHUNK_CHIPS.map((sz) => (
                    <button
                      key={sz}
                      onClick={() => patch({ chunk_size: sz })}
                      className={`px-2 py-0.5 rounded text-[10px] font-mono border cursor-pointer ${
                        config.chunk_size === sz
                          ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                          : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                      }`}
                    >
                      {sz >= 1024 ? `${sz / 1024}K` : `${sz}B`}
                    </button>
                  ))}
                </div>
              </div>

              <div className="space-y-1.5">
                <div className="flex justify-between text-[11px] text-[var(--text-3)]">
                  <span>{he ? "השהייה בין נתחים" : "Inter-Chunk Delay"}</span>
                  <span className="font-mono text-[var(--text)]">{config.inter_chunk_delay_ms} ms</span>
                </div>
                <div className="flex flex-wrap gap-1">
                  {DELAY_CHIPS.map((ms) => (
                    <button
                      key={ms}
                      onClick={() => patch({ inter_chunk_delay_ms: ms })}
                      className={`px-2 py-0.5 rounded text-[10px] font-mono border cursor-pointer ${
                        config.inter_chunk_delay_ms === ms
                          ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                          : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                      }`}
                    >
                      {ms}ms
                    </button>
                  ))}
                </div>
              </div>
            </div>

            {/* Filename Override */}
            <div className="space-y-1">
              <div className="flex justify-between text-[11px]">
                <span className="text-[var(--text-3)]">{he ? "שם קובץ שיוצג בטלפון" : "Filename Presented on Phone"}</span>
                <span className={`font-mono ${effectiveName.length > 40 ? "text-[var(--warn)]" : "text-[var(--text-4)]"}`}>
                  {effectiveName.length} chars · {nameWireBytes}B wire
                </span>
              </div>
              <input
                value={config.name_override ?? ""}
                onChange={(e) => patch({ name_override: e.target.value })}
                placeholder='Verbatim UTF-16BE (e.g. "שלום.jpg" or "Line1\nLine2")'
                className="studio-input w-full px-3 py-1.5 text-xs font-mono"
              />
            </div>

            {/* Primary Action Bar */}
            <div className="flex gap-2 pt-1">
              <input
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                placeholder={he ? "תווית ניסוי (אופציונלי)..." : "Experiment label (optional)..."}
                className="studio-input flex-1 px-3 py-2 text-xs"
              />
              {activeTransfer.active ? (
                <button
                  onClick={() => api.abortTransfer()}
                  className="px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-semibold inline-flex items-center gap-1.5 cursor-pointer"
                >
                  <Square className="w-3.5 h-3.5" /> {he ? "עצור" : "Abort"}
                </button>
              ) : (
                <button
                  disabled={sending}
                  onClick={handleSend}
                  className="px-5 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-50 text-slate-950 text-xs font-bold inline-flex items-center gap-1.5 cursor-pointer shadow-sm"
                >
                  <Send className="w-3.5 h-3.5" />
                  {sending ? (he ? "שולח..." : "Pushing...") : he ? "שלח לטלפון" : "Push to Phone"}
                </button>
              )}
            </div>
          </section>

          {/* Visual Nokia 240×320 Accept-Prompt Preview */}
          <section className="studio-card p-4 flex flex-col sm:flex-row items-center gap-4">
            <div className="w-[152px] shrink-0 rounded-2xl border-2 border-[var(--border-strong)] bg-slate-950 p-2.5 shadow-inner text-slate-100">
              <div className="w-8 h-1 rounded-full bg-slate-700 mx-auto mb-2" />
              <div className="rounded-lg bg-[#0c1a2e] border border-sky-900/60 p-2 min-h-[132px] flex flex-col justify-between text-[10px]">
                <div className="flex justify-between text-[9px] text-sky-400 font-mono border-b border-sky-900/50 pb-1">
                  <span>BT OPP</span>
                  <span>240×320</span>
                </div>
                <div className="py-1.5 space-y-1 text-center">
                  <div className="text-[9px] text-slate-400">Receive file?</div>
                  <div
                    className="font-mono text-[10px] text-white break-all whitespace-pre-wrap leading-tight max-h-14 overflow-hidden"
                    dir="auto"
                  >
                    {config.name_encoding === "omit"
                      ? "(no name)"
                      : hasHebrew && config.name_encoding === "utf16be_no_bom"
                      ? "□" + effectiveName.slice(1)
                      : effectiveName}
                  </div>
                  <div className="text-[9px] font-mono text-sky-300">
                    {config.include_length_header
                      ? `${config.length_override ?? effectiveSize} B`
                      : "0 bytes (bug!)"}
                  </div>
                </div>
                <div className="flex justify-between text-[9px] font-semibold border-t border-sky-900/50 pt-1">
                  <span className="text-emerald-400">Accept</span>
                  <span className="text-rose-400">Cancel</span>
                </div>
              </div>
              <div className="w-5 h-5 rounded-full border border-slate-700 mx-auto mt-2" />
            </div>

            <div className="flex-1 space-y-2 text-xs">
              <div className="flex items-center gap-1.5 font-semibold text-[var(--text)]">
                <Smartphone className="w-3.5 h-3.5 text-[var(--accent)]" />
                {he ? "תצוגה מקדימה של מסך הנוקיה" : "Live Nokia Screen & Wire Preview"}
              </div>
              <div className="rounded-lg bg-[var(--bg)] border border-[var(--border)] p-2 font-mono text-[10px] text-[var(--text-3)] break-all" dir="ltr">
                Name (0x01): {nameHexPreview}
              </div>
              {hasHebrew && config.name_encoding === "utf16be_no_bom" && (
                <div className="text-[11px] text-[var(--warn)] flex items-start gap-1.5">
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                  <span>First Hebrew glyph will render as □ on Nokia S30+ without U+FEFF BOM.</span>
                </div>
              )}
              {!config.include_length_header && (
                <div className="text-[11px] text-[var(--err)] flex items-start gap-1.5">
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                  <span>Omitting Length (0xC3) triggers the Nokia &ldquo;0 bytes&rdquo; empty-file hang.</span>
                </div>
              )}
              {effectiveName.length > 40 && (
                <div className="text-[11px] text-[var(--warn)] flex items-start gap-1.5">
                  <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                  <span>Exceeds btserver&apos;s 40-char filename stability cap.</span>
                </div>
              )}
            </div>
          </section>

          {/* Collapsible Expert Protocol Drawer */}
          <section className="studio-card overflow-hidden">
            <button
              onClick={() => setShowExpert(!showExpert)}
              className="w-full px-4 py-3 flex items-center justify-between text-xs font-semibold text-[var(--text-2)] hover:text-[var(--text)] cursor-pointer"
            >
              <span className="inline-flex items-center gap-2">
                <SlidersHorizontal className="w-3.5 h-3.5 text-[var(--accent)]" />
                {he ? "הגדרות פרוטוקול OBEX מתקדמות" : "Protocol & Wire Knobs (Expert)"}
              </span>
              {showExpert ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
            </button>

            {showExpert && (
              <div className="px-4 pb-4 pt-1 border-t border-[var(--border)] space-y-3">
                <div>
                  <label className="block text-[11px] text-[var(--text-3)] mb-1">OBEX Send Method</label>
                  <select
                    value={config.method}
                    onChange={(e) => patch({ method: e.target.value as SendMethod })}
                    className="studio-input w-full px-3 py-1.5 text-xs"
                  >
                    <option value="chunked_paced">Chunked & Paced (btserver default)</option>
                    <option value="single_shot_unpaced">Unpaced Blast (0ms delay)</option>
                    <option value="single_packet_put_final">Single-Packet PUT-Final</option>
                    <option value="multi_file_session">Multi-File Single Session</option>
                    <option value="prompt_only_probe">Prompt-Only Probe (0B)</option>
                  </select>
                </div>

                <div className="grid grid-cols-2 gap-2.5">
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">Pre-Send Settle (ms)</label>
                    <input
                      type="number"
                      value={config.pre_send_delay_ms}
                      onChange={(e) => patch({ pre_send_delay_ms: Number(e.target.value) })}
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">Local Max Packet (B)</label>
                    <input
                      type="number"
                      value={config.local_max_packet}
                      onChange={(e) => patch({ local_max_packet: Number(e.target.value) })}
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">Name Encoding (0x01)</label>
                    <select
                      value={config.name_encoding}
                      onChange={(e) => patch({ name_encoding: e.target.value as NameEncoding })}
                      className="studio-input w-full mt-1 px-2 py-1.5 text-xs"
                    >
                      <option value="utf16be_bom">UTF-16BE + BOM + NUL</option>
                      <option value="utf16be_no_bom">UTF-16BE NO BOM</option>
                      <option value="utf16be_no_nul">UTF-16BE NO NUL</option>
                      <option value="omit">Omit Name</option>
                    </select>
                  </div>
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">MIME Type (0x42)</label>
                    <input
                      value={config.type_header ?? ""}
                      onChange={(e) => patch({ type_header: e.target.value })}
                      placeholder="omit or image/jpeg"
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">RFCOMM Channel (0=SDP)</label>
                    <input
                      type="number"
                      min={0}
                      max={30}
                      value={config.rfcomm_channel ?? 0}
                      onChange={(e) => patch({ rfcomm_channel: Number(e.target.value) })}
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">Retries (btserver: 6)</label>
                    <input
                      type="number"
                      min={1}
                      max={10}
                      value={config.max_retries}
                      onChange={(e) => patch({ max_retries: Number(e.target.value) })}
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                </div>

                {config.method === "multi_file_session" && (
                  <div>
                    <label className="text-[11px] text-[var(--text-3)]">Files per OBEX Session</label>
                    <input
                      type="number"
                      min={2}
                      max={10}
                      value={config.multi_file_count ?? 2}
                      onChange={(e) => patch({ multi_file_count: Number(e.target.value) })}
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                )}

                <div className="flex flex-wrap gap-4 pt-1 text-xs text-[var(--text-2)]">
                  <label className="inline-flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={config.include_length_header}
                      onChange={(e) => patch({ include_length_header: e.target.checked })}
                      className="accent-[var(--accent)]"
                    />
                    Length (0xC3)
                  </label>
                  <label className="inline-flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={config.send_disconnect}
                      onChange={(e) => patch({ send_disconnect: e.target.checked })}
                      className="accent-[var(--accent)]"
                    />
                    DISCONNECT (0x81)
                  </label>
                </div>
              </div>
            )}
          </section>
        </div>

        {/* Right: Live Telemetry Chart, Wire Trace & Inbound Receiver */}
        <div className="xl:col-span-7 space-y-4">
          <section className="studio-card p-4 space-y-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                {he ? "טלמטריית חבילות OBEX בזמן אמת" : "Live OBEX Packet Telemetry & Wire Trace"}
              </h2>
              {lastExperiment && !activeTransfer.active && (
                <span
                  className={`inline-flex items-center gap-1.5 text-[11px] font-medium px-2.5 py-0.5 rounded-full ${
                    lastExperiment.report.success
                      ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                      : "bg-[var(--err-soft)] text-[var(--err)]"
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
                      )}ms · MaxPkt ${lastExperiment.report.negotiated_max_packet}B`
                    : lastExperiment.report.error}
                </span>
              )}
            </div>

            {activeTransfer.active && (
              <div className="rounded-xl bg-[var(--accent-soft)] border border-[var(--accent)]/40 p-3 space-y-2">
                <div className="flex justify-between text-xs">
                  <span className="font-semibold text-[var(--accent)]">
                    [{activeTransfer.actor || "user"}] {activeTransfer.file_name} → {activeTransfer.target_mac}
                  </span>
                  <span className="font-mono text-[var(--text)]">
                    {activeTransfer.bytes_sent} / {activeTransfer.total_bytes} B
                  </span>
                </div>
                <div className="w-full h-2 bg-[var(--bg)] rounded-full overflow-hidden">
                  <div
                    className="h-full bg-[var(--accent)] transition-all"
                    style={{
                      width: `${
                        activeTransfer.total_bytes > 0
                          ? Math.min(100, (activeTransfer.bytes_sent / activeTransfer.total_bytes) * 100)
                          : 100
                      }%`,
                    }}
                  />
                </div>
                <p className="text-[11px] font-mono text-[var(--text-2)]">{activeTransfer.last_status}</p>
              </div>
            )}

            {/* Per-Packet ACK Latency Visual Chart */}
            {packetsToShow.length > 0 && (
              <div className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-1.5">
                <div className="flex justify-between text-[10px] font-mono text-[var(--text-4)]">
                  <span>ACK Latency per Packet (ms) — amber = phone Accept pause (&gt;1s)</span>
                  <span>Peak: {maxAckMs.toFixed(0)} ms</span>
                </div>
                <div className="flex items-end gap-1 h-16 pt-1 overflow-x-auto">
                  {packetsToShow.slice(-48).map((p) => {
                    const pct = Math.max(8, Math.min(100, (p.ack_wait_ms / maxAckMs) * 100));
                    const color =
                      p.response_hex !== "0x90" && p.response_hex !== "0xA0"
                        ? "bg-[var(--err)]"
                        : p.ack_wait_ms > 1000
                        ? "bg-[var(--warn)]"
                        : "bg-[var(--accent)]";
                    return (
                      <div
                        key={`${p.index}-${p.timestamp}`}
                        title={`#${p.index} ${p.phase}: ${p.ack_wait_ms.toFixed(1)}ms (${p.throughput_kbps} KB/s)`}
                        className={`flex-1 min-w-[6px] max-w-[18px] rounded-t ${color} opacity-85 hover:opacity-100 transition-all`}
                        style={{ height: `${pct}%` }}
                      />
                    );
                  })}
                </div>
              </div>
            )}

            {/* Packet Table */}
            <div className="overflow-x-auto max-h-[320px] overflow-y-auto rounded-xl border border-[var(--border)]">
              <table className="w-full text-xs text-left font-mono" dir="ltr">
                <thead className="bg-[var(--surface-2)] text-[var(--text-3)] sticky top-0">
                  <tr>
                    <th className="px-2.5 py-2">#</th>
                    <th className="px-2.5 py-2">Phase</th>
                    <th className="px-2.5 py-2">Wire</th>
                    <th className="px-2.5 py-2">Body</th>
                    <th className="px-2.5 py-2">Phone ACK</th>
                    <th className="px-2.5 py-2">ACK Wait</th>
                    <th className="px-2.5 py-2">Speed</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {packetsToShow.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-3 py-8 text-center text-[var(--text-4)] font-sans">
                        {he
                          ? "בצע שליחה או הרץ btstudio send מסוכן IronHost כדי לראות כל חבילת OBEX בזמן אמת."
                          : "Push a file (or run btstudio send from an IronHost agent) to stream every OBEX packet live."}
                      </td>
                    </tr>
                  ) : (
                    packetsToShow.map((p) => (
                      <tr key={`${p.index}-${p.timestamp}`} className="hover:bg-[var(--surface-2)]/50">
                        <td className="px-2.5 py-1.5 text-[var(--text-4)]">{p.index}</td>
                        <td className="px-2.5 py-1.5 text-[var(--accent)] font-semibold">{p.phase}</td>
                        <td className="px-2.5 py-1.5">{p.wire_bytes}B</td>
                        <td className="px-2.5 py-1.5">{p.body_bytes}B</td>
                        <td
                          className={`px-2.5 py-1.5 ${
                            p.response_hex === "0x90" || p.response_hex === "0xA0"
                              ? "text-[var(--ok)]"
                              : "text-[var(--err)]"
                          }`}
                        >
                          {p.response_name}
                        </td>
                        <td className={`px-2.5 py-1.5 ${p.ack_wait_ms > 1000 ? "text-[var(--warn)] font-semibold" : ""}`}>
                          {p.ack_wait_ms.toFixed(1)}ms
                        </td>
                        <td className="px-2.5 py-1.5 text-[var(--text-2)]">
                          {p.throughput_kbps > 0 ? `${p.throughput_kbps} KB/s` : "—"}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>

          {/* Inbound OBEX OPP Receiver */}
          <section className="studio-card p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)] flex items-center gap-1.5">
                  <Download className="w-3.5 h-3.5" />
                  {he ? "מקלט OBEX נכנס (טלפון → מחשב)" : "Inbound OBEX OPP Receiver (Phone → PC)"}
                </h2>
                <p className="text-[11px] text-[var(--text-3)] mt-0.5">
                  {he
                    ? "האזן ל־UUID 0x1105 כדי לבדוק אילו כותרות וגודל חבילה הטלפון שולח."
                    : "Listen on UUID 0x1105 to inspect exact OBEX headers and max packet size sent by the phone."}
                </p>
              </div>
              <button
                onClick={toggleReceiver}
                className={`px-3 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 border cursor-pointer ${
                  receiverRunning
                    ? "bg-[var(--ok-soft)] text-[var(--ok)] border-[var(--ok)]/40"
                    : "bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] border-[var(--border)]"
                }`}
              >
                <Radio className={`w-3.5 h-3.5 ${receiverRunning ? "animate-pulse" : ""}`} />
                {receiverRunning ? (he ? "מאזין (עצור)" : "Listening (Stop)") : he ? "הפעל מקלט" : "Start Listener"}
              </button>
            </div>

            {inboundFiles.length > 0 && (
              <div className="space-y-2 max-h-44 overflow-y-auto">
                {inboundFiles.map((f) => (
                  <div key={f.id} className="rounded-lg bg-[var(--bg)] border border-[var(--border)] p-2.5 text-xs space-y-1">
                    <div className="flex justify-between font-mono">
                      <span className="text-[var(--ok)] font-semibold">{f.raw_name || f.safe_name}</span>
                      <span className="text-[var(--text-3)]">
                        {f.size}B · MaxPkt {f.remote_max_packet}B · {f.remote_mac}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
};
