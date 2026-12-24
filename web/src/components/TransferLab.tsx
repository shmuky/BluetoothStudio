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
  Smartphone,
  Bookmark,
} from "lucide-react";
import { api } from "../api";
import type {
  ActiveTransferStatus,
  DeviceInfo,
  ExperimentRecord,
  ExtensionMode,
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
  onNotice?: (msg: string) => void;
}

const SYNTH_PRESETS = [
  { id: "nokia_jpg", label: "Nokia 240×320 JPEG (~4 KB)", size: 3704 },
  { id: "prompt_0b", label: "0-Byte Probe (Name test)", size: 0 },
  { id: "text_1kb", label: "Text File (1 KB)", size: 1024 },
  { id: "bin_100kb", label: "Speed Test (100 KB)", size: 102400 },
  { id: "bin_1mb", label: "Large File (1 MB)", size: 1048576 },
  { id: "custom_bytes", label: "Custom Size...", size: 32768 },
];

export const TransferLab: React.FC<Props> = ({
  he,
  config,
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
  onNotice,
}) => {
  const [sourceMode, setSourceMode] = useState<"preset" | "file">("preset");
  const [preset, setPreset] = useState("nokia_jpg");
  const [customBytes, setCustomBytes] = useState(32768);
  const [pickedFile, setPickedFile] = useState<{ name: string; size: number; b64: string } | null>(null);
  const [sending, setSending] = useState(false);
  const [editValues, setEditValues] = useState(false);
  const [randomName, setRandomName] = useState(false);
  const [extensionMode, setExtensionMode] = useState<ExtensionMode>("omit");
  const [customExt, setCustomExt] = useState("");
  const [randomStemPreview, setRandomStemPreview] = useState("");
  const fileInputRef = useRef<HTMLInputElement>(null);

  const baseSubmissionName =
    sourceMode === "file" && pickedFile
      ? pickedFile.name
      : preset === "nokia_jpg"
      ? "nokia_240x320.jpg"
      : preset === "text_1kb"
      ? "test_1kb.txt"
      : preset === "prompt_0b"
      ? "Hello Nokia"
      : preset + ".bin";

  const makeRandomStem = (len = 8) => {
    const chars = "abcdefghijklmnopqrstuvwxyz0123456789";
    let token = "";
    for (let i = 0; i < len; i++) {
      token += chars[Math.floor(Math.random() * chars.length)];
    }
    return token;
  };

  const resolvePreviewExt = () => {
    if (extensionMode === "omit") return "";
    if (extensionMode === "custom") {
      const cleaned = customExt.trim().replace(/^\.+/, "").replace(/[^a-zA-Z0-9]/g, "");
      return cleaned ? `.${cleaned}` : "";
    }
    const dot = baseSubmissionName.lastIndexOf(".");
    if (dot > 0 && dot < baseSubmissionName.length - 1) {
      const cleaned = baseSubmissionName.slice(dot + 1).replace(/[^a-zA-Z0-9]/g, "");
      return cleaned ? `.${cleaned}` : "";
    }
    return "";
  };

  const effectiveName = randomName
    ? `${randomStemPreview || "a1b2c3d4"}${resolvePreviewExt()}`
    : config.name_override?.trim() || baseSubmissionName;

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

  const patch = (partial: Partial<SendConfig>) => onConfigChange({ ...config, ...partial });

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

  const handleSaveAsPreset = async () => {
    const defaultLabel = `${sourceMode === "file" && pickedFile ? pickedFile.name : preset} (${config.chunk_size}B/${config.inter_chunk_delay_ms}ms)`;
    const name = window.prompt(he ? "שם לתבנית השליחה:" : "Name for saved send configuration:", defaultLabel);
    if (!name || !name.trim()) return;
    try {
      await api.saveSendConfig({
        name: name.trim(),
        target_mac: targetMAC.trim(),
        synthetic_preset: sourceMode === "preset" ? preset : "",
        synthetic_bytes: sourceMode === "preset" && preset === "custom_bytes" ? customBytes : 0,
        file_name: sourceMode === "file" && pickedFile ? pickedFile.name : "",
        content_base64: sourceMode === "file" && pickedFile ? pickedFile.b64 : "",
        random_name: randomName,
        random_name_len: 8,
        extension_mode: extensionMode,
        custom_extension: customExt,
        config,
      });
      onNotice?.(he ? `נשמרה תבנית "${name.trim()}"` : `Saved configuration "${name.trim()}"`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleSend = async () => {
    if (!targetMAC.trim()) {
      onError(he ? "בחר טלפון יעד תחילה." : "Select a target phone MAC first.");
      return;
    }
    setSending(true);
    try {
      const payload: Record<string, unknown> = {
        target_mac: targetMAC.trim(),
        config,
        random_name: randomName,
        random_name_len: 8,
        extension_mode: extensionMode,
        custom_extension: customExt,
        intent: "Manual OBEX push",
      };
      if (sourceMode === "file" && pickedFile) {
        payload.file_name = pickedFile.name;
        payload.content_base64 = pickedFile.b64;
      } else {
        payload.synthetic_preset = preset;
        if (preset === "custom_bytes") payload.synthetic_bytes = customBytes;
      }
      await api.sendFile(payload);
      if (randomName) {
        setRandomStemPreview(makeRandomStem(8));
      }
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
    <div className="space-y-4">
      {/* Compact Top Push Bar */}
      <section className="studio-card p-4 space-y-3">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-2.5 items-center">
          {/* Target Phone */}
          <div className="lg:col-span-3">
            <select
              value={targetMAC}
              onChange={(e) => onSelectTarget(e.target.value)}
              className="studio-input w-full px-3 py-2 text-xs font-mono"
            >
              <option value="">{he ? "בחר טלפון..." : "Select target phone..."}</option>
              {devices.map((d) => (
                <option key={d.address} value={d.address}>
                  {d.is_likely_dumb_phone ? "📱 " : ""}
                  {d.name || d.address} ({d.address})
                </option>
              ))}
            </select>
          </div>

          {/* Payload */}
          <div className="lg:col-span-3 flex gap-1.5">
            <select
              value={sourceMode === "file" ? "__file__" : preset}
              onChange={(e) => {
                if (e.target.value === "__file__") {
                  fileInputRef.current?.click();
                } else {
                  setSourceMode("preset");
                  setPreset(e.target.value);
                }
              }}
              className="studio-input flex-1 px-2.5 py-2 text-xs"
            >
              {SYNTH_PRESETS.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
              {pickedFile && <option value="__file__">📄 {pickedFile.name}</option>}
            </select>
            <button
              onClick={() => fileInputRef.current?.click()}
              title="Pick local file"
              className="px-2.5 py-2 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] text-[var(--text-2)] cursor-pointer"
            >
              <Upload className="w-3.5 h-3.5" />
            </button>
            <input ref={fileInputRef} type="file" className="hidden" onChange={handleFilePick} />
          </div>

          {/* Filename Override + Random Name Checkbox */}
          <div className="lg:col-span-4 flex items-center gap-2">
            <input
              value={randomName ? effectiveName : config.name_override ?? ""}
              disabled={randomName}
              onChange={(e) => patch({ name_override: e.target.value })}
              placeholder={he ? "שם קובץ שיוצג בטלפון (אופציונלי)..." : "Filename on phone (optional override)..."}
              className="studio-input flex-1 min-w-0 px-3 py-2 text-xs font-mono disabled:opacity-70"
            />
            <label
              title={
                he
                  ? "יוצר שם אקראי ייחודי (אותיות ומספרים בלבד) בכל שליחה; הסיומת נשלטת בנפרד"
                  : "Generates a unique random alphanumeric name (a-z, 0-9) on every push; extension is controlled separately"
              }
              className="inline-flex items-center gap-1.5 text-xs text-[var(--text-2)] whitespace-nowrap cursor-pointer select-none px-2 py-2 rounded-lg bg-[var(--surface-2)] border border-[var(--border)] hover:border-[var(--accent)]"
            >
              <input
                type="checkbox"
                checked={randomName}
                onChange={(e) => {
                  const checked = e.target.checked;
                  setRandomName(checked);
                  if (checked && !randomStemPreview) {
                    setRandomStemPreview(makeRandomStem(8));
                  }
                }}
                className="accent-[var(--accent)]"
              />
              <span>{he ? "שם אקראי" : "Random Name"}</span>
            </label>
          </div>

          {/* Push / Abort */}
          <div className="lg:col-span-2 flex justify-end">
            {activeTransfer.active ? (
              <button
                onClick={() => api.abortTransfer()}
                className="w-full py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer"
              >
                <Square className="w-3.5 h-3.5" /> {he ? "עצור" : "Abort"}
              </button>
            ) : (
              <button
                disabled={sending}
                onClick={handleSend}
                className="w-full py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-50 text-slate-950 text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer"
              >
                <Send className="w-3.5 h-3.5" />
                {sending ? (he ? "שולח..." : "Sending...") : he ? "שלח" : "Push"}
              </button>
            )}
          </div>
        </div>

        {/* Independent Extension Control when Random Name is enabled */}
        {randomName && (
          <div className="flex flex-wrap items-center gap-2.5 text-xs">
            <span className="text-[var(--text-3)]">
              {he ? "סיומת עבור שם אקראי (נפרדת מהשם):" : "Extension for random name (independent):"}
            </span>
            <select
              value={extensionMode}
              onChange={(e) => setExtensionMode(e.target.value as ExtensionMode)}
              className="studio-input px-2.5 py-1 text-xs"
            >
              <option value="omit">{he ? "ללא סיומת (שם בלבד)" : "Omit extension (name only)"}</option>
              <option value="auto">{he ? "אוטומטי מהקובץ/תבנית" : "Match file / preset"}</option>
              <option value="custom">{he ? "סיומת מותאמת..." : "Custom extension..."}</option>
            </select>
            {extensionMode === "custom" && (
              <input
                value={customExt}
                onChange={(e) => setCustomExt(e.target.value)}
                placeholder=".mp4 / .jpg / .txt"
                className="studio-input w-28 px-2.5 py-1 text-xs font-mono"
              />
            )}
            <span className="text-[11px] font-mono text-[var(--accent)]">
              {he ? "דוגמה:" : "Next:"} {effectiveName}
            </span>
          </div>
        )}

        {sourceMode === "preset" && preset === "custom_bytes" && (
          <div className="flex items-center gap-2 text-xs">
            <span className="text-[var(--text-3)]">Custom size (bytes):</span>
            <input
              type="number"
              min={0}
              max={52428800}
              value={customBytes}
              onChange={(e) => setCustomBytes(Number(e.target.value))}
              className="studio-input w-36 px-2.5 py-1 text-xs font-mono"
            />
          </div>
        )}

        {/* Compact Live Values Strip (All active parameters at a glance) */}
        <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
          <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-mono">
            {[
              `method=${config.method}`,
              `chunk=${config.chunk_size}B`,
              `delay=${config.inter_chunk_delay_ms}ms`,
              `settle=${config.pre_send_delay_ms}ms`,
              `enc=${config.name_encoding}`,
              `len=${config.include_length_header ? "0xC3" : "OFF"}`,
              config.type_header ? `mime=${config.type_header}` : null,
              config.enable_srm ? `srm=0x97` : null,
              `disc=${config.send_disconnect ? "ON" : "OFF"}`,
            ]
              .filter(Boolean)
              .map((tag) => (
                <button
                  key={tag}
                  onClick={() => setEditValues(!editValues)}
                  className="px-2 py-0.5 rounded-md bg-[var(--bg)] border border-[var(--border)] text-[var(--text-2)] hover:border-[var(--accent)] cursor-pointer"
                >
                  {tag}
                </button>
              ))}
          </div>

          <div className="flex items-center gap-1.5">
            <button
              onClick={handleSaveAsPreset}
              className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[11px] text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
            >
              <Bookmark className="w-3 h-3 text-[var(--accent)]" /> {he ? "שמור תבנית" : "Save Config"}
            </button>
            <button
              onClick={handleResetDefaults}
              className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[11px] text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
            >
              <RotateCcw className="w-3 h-3" /> btserver Defaults
            </button>
            <button
              onClick={() => setEditValues(!editValues)}
              className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[11px] text-[var(--accent)] font-semibold inline-flex items-center gap-1 cursor-pointer"
            >
              <SlidersHorizontal className="w-3 h-3" />
              {editValues ? (he ? "סגור ערכים" : "Hide Editor") : he ? "ערוך ערכים" : "Edit Values"}
              {editValues ? <ChevronUp className="w-3 h-3" /> : <ChevronDown className="w-3 h-3" />}
            </button>
          </div>
        </div>

        {/* Collapsible Inline Values Editor */}
        {editValues && (
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5 pt-3 border-t border-[var(--border)] text-xs">
            <div>
              <label className="text-[10px] text-[var(--text-4)]">Method</label>
              <select
                value={config.method}
                onChange={(e) => patch({ method: e.target.value as SendMethod })}
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs"
              >
                <option value="chunked_paced">chunked_paced</option>
                <option value="single_shot_unpaced">single_shot_unpaced</option>
                <option value="single_packet_put_final">single_packet_put_final</option>
                <option value="multi_file_session">multi_file_session</option>
                <option value="prompt_only_probe">prompt_only_probe</option>
              </select>
            </div>
            <div>
              <label className="text-[10px] text-[var(--text-4)]">Chunk (B)</label>
              <input
                type="number"
                value={config.chunk_size}
                onChange={(e) => patch({ chunk_size: Number(e.target.value) })}
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="text-[10px] text-[var(--text-4)]">Delay (ms)</label>
              <input
                type="number"
                value={config.inter_chunk_delay_ms}
                onChange={(e) => patch({ inter_chunk_delay_ms: Number(e.target.value) })}
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="text-[10px] text-[var(--text-4)]">Settle (ms)</label>
              <input
                type="number"
                value={config.pre_send_delay_ms}
                onChange={(e) => patch({ pre_send_delay_ms: Number(e.target.value) })}
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
              />
            </div>
            <div>
              <label className="text-[10px] text-[var(--text-4)]">Name Encoding</label>
              <select
                value={config.name_encoding}
                onChange={(e) => patch({ name_encoding: e.target.value as NameEncoding })}
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs"
              >
                <option value="utf16be_bom">utf16be_bom</option>
                <option value="utf16be_no_bom">utf16be_no_bom</option>
                <option value="utf16be_no_nul">utf16be_no_nul</option>
                <option value="omit">omit</option>
              </select>
            </div>
            <div>
              <label className="text-[10px] text-[var(--text-4)]">MIME (0x42)</label>
              <input
                value={config.type_header ?? ""}
                onChange={(e) => patch({ type_header: e.target.value })}
                placeholder="omit"
                className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
              />
            </div>
            <div className="col-span-2 sm:col-span-3 lg:col-span-6 flex flex-wrap items-center gap-4 pt-1">
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.include_length_header}
                  onChange={(e) => patch({ include_length_header: e.target.checked })}
                  className="accent-[var(--accent)]"
                />
                Length (0xC3)
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={Boolean(config.enable_srm)}
                  onChange={(e) => patch({ enable_srm: e.target.checked })}
                  className="accent-[var(--accent)]"
                />
                OBEX SRM (0x97=0x01)
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.send_disconnect}
                  onChange={(e) => patch({ send_disconnect: e.target.checked })}
                  className="accent-[var(--accent)]"
                />
                DISCONNECT (0x81)
              </label>
              {config.method === "multi_file_session" && (
                <label className="inline-flex items-center gap-1.5">
                  Files/session:
                  <input
                    type="number"
                    min={2}
                    max={10}
                    value={config.multi_file_count ?? 2}
                    onChange={(e) => patch({ multi_file_count: Number(e.target.value) })}
                    className="studio-input w-14 px-2 py-0.5 text-xs font-mono"
                  />
                </label>
              )}
            </div>
          </div>
        )}
      </section>

      {/* Live Result + Telemetry + Nokia Preview */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-4">
        {/* Left: Live Telemetry & Wire Trace */}
        <div className="xl:col-span-8 space-y-4">
          <section className="studio-card p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                {he ? "תוצאה וטלמטריית חבילות" : "Live Result & OBEX Wire Trace"}
              </h2>
              {lastExperiment && !activeTransfer.active && (
                <span
                  className={`inline-flex items-center gap-1.5 text-xs font-semibold px-2.5 py-0.5 rounded-full ${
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
                    ? `${lastExperiment.report.avg_throughput_kbps} KB/s${
                        lastExperiment.report.data_throughput_kbps
                          ? ` (data ${lastExperiment.report.data_throughput_kbps} KB/s)`
                          : ""
                      } · ${Math.round(lastExperiment.report.total_duration_ms)}ms · MaxPkt ${
                        lastExperiment.report.negotiated_max_packet
                      }B${lastExperiment.report.srm_negotiated ? " · SRM ON" : ""}`
                    : lastExperiment.report.error}
                </span>
              )}
            </div>

            {activeTransfer.active && (
              <div className="rounded-xl bg-[var(--accent-soft)] border border-[var(--accent)]/40 p-3 space-y-1.5">
                <div className="flex justify-between text-xs font-mono">
                  <span className="text-[var(--accent)] font-semibold">{activeTransfer.file_name}</span>
                  <span>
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
                <div className="text-[11px] font-mono text-[var(--text-3)]">{activeTransfer.last_status}</div>
              </div>
            )}

            {packetsToShow.length > 0 && (
              <div className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-2.5">
                <div className="flex items-end gap-1 h-12 overflow-x-auto">
                  {packetsToShow.slice(-60).map((p) => {
                    const pct = Math.max(10, Math.min(100, (p.ack_wait_ms / maxAckMs) * 100));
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
                        className={`flex-1 min-w-[5px] max-w-[16px] rounded-t ${color}`}
                        style={{ height: `${pct}%` }}
                      />
                    );
                  })}
                </div>
              </div>
            )}

            <div className="overflow-x-auto max-h-[300px] overflow-y-auto rounded-xl border border-[var(--border)]">
              <table className="w-full text-xs text-left font-mono" dir="ltr">
                <thead className="bg-[var(--surface-2)] text-[var(--text-3)] sticky top-0">
                  <tr>
                    <th className="px-2.5 py-2">#</th>
                    <th className="px-2.5 py-2">Phase</th>
                    <th className="px-2.5 py-2">Wire</th>
                    <th className="px-2.5 py-2">Body</th>
                    <th className="px-2.5 py-2">Phone ACK</th>
                    <th className="px-2.5 py-2">ACK ms</th>
                    <th className="px-2.5 py-2">KB/s</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {packetsToShow.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-3 py-6 text-center text-[var(--text-4)] font-sans">
                        Click Push or switch to Limit-Finder for automated testing.
                      </td>
                    </tr>
                  ) : (
                    packetsToShow.map((p) => (
                      <tr key={`${p.index}-${p.timestamp}`}>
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
                        <td className="px-2.5 py-1.5">{p.ack_wait_ms.toFixed(1)}</td>
                        <td className="px-2.5 py-1.5">{p.throughput_kbps > 0 ? p.throughput_kbps : "—"}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </div>

        {/* Right: Nokia Preview + Inbound Receiver */}
        <div className="xl:col-span-4 space-y-4">
          <section className="studio-card p-4 space-y-3">
            <div className="flex items-center justify-between text-xs font-semibold text-[var(--text)]">
              <span className="inline-flex items-center gap-1.5">
                <Smartphone className="w-3.5 h-3.5 text-[var(--accent)]" />
                Nokia Preview ({nameWireBytes}B wire)
              </span>
              <span className="font-mono text-[10px] text-[var(--text-4)]">{effectiveName.length} chars</span>
            </div>
            <div className="rounded-xl bg-[#0c1a2e] border border-sky-900/60 p-3 text-center space-y-1">
              <div className="font-mono text-xs text-white break-all whitespace-pre-wrap" dir="auto">
                {config.name_encoding === "omit"
                  ? "(no name)"
                  : hasHebrew && config.name_encoding === "utf16be_no_bom"
                  ? "□" + effectiveName.slice(1)
                  : effectiveName}
              </div>
              <div className="text-[10px] font-mono text-sky-300">
                {config.include_length_header ? `${effectiveSize} B` : "0 bytes (Length omitted)"}
              </div>
            </div>
            {hasHebrew && config.name_encoding === "utf16be_no_bom" && (
              <p className="text-[11px] text-[var(--warn)] flex items-center gap-1">
                <AlertTriangle className="w-3.5 h-3.5 shrink-0" /> Missing U+FEFF BOM on Hebrew filename
              </p>
            )}
            {/[?*:/\\<>|"]/.test(effectiveName) && (
              <p className="text-[11px] text-[var(--err)] flex items-center gap-1">
                <AlertTriangle className="w-3.5 h-3.5 shrink-0" /> Contains FAT-illegal symbol (Nokia rejects with 0xD0)
              </p>
            )}
          </section>

          <section className="studio-card p-4 space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-[var(--accent)] inline-flex items-center gap-1.5">
                <Download className="w-3.5 h-3.5" /> Inbound OPP (Phone → PC)
              </span>
              <button
                onClick={toggleReceiver}
                className={`px-2.5 py-1 rounded-lg text-[11px] font-semibold inline-flex items-center gap-1 border cursor-pointer ${
                  receiverRunning
                    ? "bg-[var(--ok-soft)] text-[var(--ok)] border-[var(--ok)]/40"
                    : "bg-[var(--surface-2)] text-[var(--text-2)] border-[var(--border)]"
                }`}
              >
                <Radio className={`w-3 h-3 ${receiverRunning ? "animate-pulse" : ""}`} />
                {receiverRunning ? "Stop" : "Listen"}
              </button>
            </div>
            {inboundFiles.length > 0 && (
              <div className="space-y-1.5 max-h-36 overflow-y-auto text-[11px] font-mono">
                {inboundFiles.map((f) => (
                  <div key={f.id} className="rounded-lg bg-[var(--bg)] border border-[var(--border)] px-2.5 py-1.5 flex justify-between">
                    <span className="text-[var(--ok)] truncate">{f.raw_name || f.safe_name}</span>
                    <span className="text-[var(--text-4)] shrink-0">{f.size}B</span>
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
