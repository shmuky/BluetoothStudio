import React, { useRef, useState } from "react";
import {
  Bookmark,
  CalendarClock,
  Play,
  Square,
  Plus,
  Trash2,
  Edit3,
  Copy,
  Send,
  Upload,
  ArrowUpRight,
  CheckCircle2,
  AlertCircle,
  Zap,
} from "lucide-react";
import { api } from "../api";
import type {
  DeviceInfo,
  ExtensionMode,
  NameEncoding,
  SavedSendConfig,
  ScheduleBatchItem,
  ScheduleJob,
  SendConfig,
  SendMethod,
} from "../types";

interface Props {
  he: boolean;
  devices: DeviceInfo[];
  targetMAC: string;
  btServerDefaults: SendConfig;
  savedConfigs: SavedSendConfig[];
  schedules: ScheduleJob[];
  onLoadIntoLab: (sc: SavedSendConfig) => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}

const PRESETS = [
  { id: "nokia_jpg", label: "Nokia 240x320 JPEG (3.7 KB)" },
  { id: "prompt_0b", label: "0-Byte Prompt Probe (0 B)" },
  { id: "text_1kb", label: "UTF-8 Text (1 KB)" },
  { id: "bin_100kb", label: "Chunk Test (100 KB)" },
  { id: "bin_1mb", label: "Large Binary (1 MB)" },
  { id: "bin_5mb", label: "Stress Binary (5 MB)" },
  { id: "custom_bytes", label: "Custom Size..." },
];

export const SavedAndSchedulerView: React.FC<Props> = ({
  he,
  devices,
  targetMAC,
  btServerDefaults,
  savedConfigs,
  schedules,
  onLoadIntoLab,
  onError,
  onNotice,
}) => {
  const [subTab, setSubTab] = useState<"configs" | "scheduler">("configs");

  // --- Saved Config Editor State ---
  const [editingCfg, setEditingCfg] = useState<SavedSendConfig | null>(null);
  const [runningCfgId, setRunningCfgId] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const blankConfig = (): SavedSendConfig => ({
    id: "",
    name: "",
    description: "",
    target_mac: targetMAC || "",
    synthetic_preset: "nokia_jpg",
    synthetic_bytes: 32768,
    file_name: "",
    content_base64: "",
    random_name: true,
    random_name_len: 8,
    extension_mode: "omit",
    custom_extension: "",
    config: { ...btServerDefaults },
  });

  const handlePickFileForCfg = (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (!f || !editingCfg) return;
    const reader = new FileReader();
    reader.onload = () => {
      const b64 = typeof reader.result === "string" ? reader.result : "";
      setEditingCfg({
        ...editingCfg,
        synthetic_preset: "",
        file_name: f.name,
        content_base64: b64,
      });
    };
    reader.readAsDataURL(f);
  };

  const handleSaveConfig = async () => {
    if (!editingCfg) return;
    if (!editingCfg.name.trim()) {
      onError(he ? "יש להזין שם לתבנית." : "Configuration name is required.");
      return;
    }
    try {
      const saved = await api.saveSendConfig(editingCfg as unknown as Record<string, unknown>);
      setEditingCfg(null);
      onNotice(he ? `נשמרה תבנית "${saved.name}"` : `Saved configuration "${saved.name}"`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleDeleteConfig = async (sc: SavedSendConfig) => {
    try {
      await api.deleteSendConfig(sc.id);
      onNotice(`Deleted "${sc.name}"`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleRunConfig = async (sc: SavedSendConfig) => {
    const mac = sc.target_mac || targetMAC;
    if (!mac) {
      onError(he ? "בחר טלפון יעד תחילה." : "Select a target phone MAC first.");
      return;
    }
    setRunningCfgId(sc.id);
    try {
      const exp = await api.runSavedConfig(sc.id, mac);
      if (exp.report.success) {
        onNotice(`Sent "${exp.report.file_name_sent}" (${exp.report.avg_throughput_kbps} KB/s)`);
      } else {
        onError(exp.report.error || "Send failed");
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setRunningCfgId(null);
    }
  };

  // --- Scheduler Editor State ---
  const [editingJob, setEditingJob] = useState<ScheduleJob | null>(null);
  const [busyJobId, setBusyJobId] = useState<string | null>(null);

  const blankJob = (): ScheduleJob => ({
    id: "",
    name: "",
    target_mac: targetMAC || "",
    items: savedConfigs.length > 0 ? [{ saved_config_id: savedConfigs[0].id, count: 1 }] : [],
    interval_seconds: 60,
    delay_between_items_ms: 1000,
    max_runs: 0,
    stop_on_error: false,
    enabled: false,
    running: false,
    runs_completed: 0,
    total_sent: 0,
    total_failed: 0,
  });

  const handleSaveJob = async () => {
    if (!editingJob) return;
    if (!editingJob.name.trim()) {
      onError(he ? "יש להזין שם למשימת התזמון." : "Schedule name is required.");
      return;
    }
    if (!editingJob.items || editingJob.items.length === 0) {
      onError(he ? "הוסף לפחות פריט אחד למנת השליחה." : "Add at least one saved configuration to the batch.");
      return;
    }
    try {
      const saved = await api.saveSchedule(editingJob as unknown as Record<string, unknown>);
      setEditingJob(null);
      onNotice(he ? `נשמר תזמון "${saved.name}"` : `Saved schedule "${saved.name}"`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleToggleJob = async (job: ScheduleJob) => {
    setBusyJobId(job.id);
    try {
      if (job.running) {
        await api.stopSchedule(job.id);
        onNotice(`Stopped schedule "${job.name}"`);
      } else {
        await api.startSchedule(job.id);
        onNotice(`Started schedule "${job.name}" (every ${job.interval_seconds}s)`);
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusyJobId(null);
    }
  };

  const handleRunJobNow = async (job: ScheduleJob) => {
    setBusyJobId(job.id);
    try {
      const updated = await api.runScheduleNow(job.id);
      onNotice(`Batch "${updated.name}" ran: ${updated.last_status}`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusyJobId(null);
    }
  };

  const handleDeleteJob = async (job: ScheduleJob) => {
    try {
      await api.deleteSchedule(job.id);
      onNotice(`Deleted schedule "${job.name}"`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const cfgNameById = (id: string) =>
    savedConfigs.find((c) => c.id === id)?.name || id;

  return (
    <div className="space-y-4">
      {/* Sub-navigation bar */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-xl bg-[var(--surface)] border border-[var(--border)] p-1 gap-1">
          <button
            onClick={() => setSubTab("configs")}
            className={`px-3.5 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 cursor-pointer transition ${
              subTab === "configs"
                ? "bg-[var(--accent)] text-slate-950"
                : "text-[var(--text-2)] hover:text-[var(--text)]"
            }`}
          >
            <Bookmark className="w-3.5 h-3.5" />
            {he ? `תבניות שליחה שמורות (${savedConfigs.length})` : `Saved Send Configurations (${savedConfigs.length})`}
          </button>
          <button
            onClick={() => setSubTab("scheduler")}
            className={`px-3.5 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 cursor-pointer transition ${
              subTab === "scheduler"
                ? "bg-[var(--accent)] text-slate-950"
                : "text-[var(--text-2)] hover:text-[var(--text)]"
            }`}
          >
            <CalendarClock className="w-3.5 h-3.5" />
            {he ? `תזמון מנות שליחה (${schedules.length})` : `Batch Scheduler (${schedules.length})`}
          </button>
        </div>

        {subTab === "configs" ? (
          <button
            onClick={() => setEditingCfg(blankConfig())}
            className="px-3.5 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 text-slate-950 text-xs font-bold inline-flex items-center gap-1.5 cursor-pointer"
          >
            <Plus className="w-3.5 h-3.5" />
            {he ? "תבנית שליחה חדשה" : "New Saved Config"}
          </button>
        ) : (
          <button
            disabled={savedConfigs.length === 0}
            onClick={() => setEditingJob(blankJob())}
            className="px-3.5 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-40 text-slate-950 text-xs font-bold inline-flex items-center gap-1.5 cursor-pointer"
          >
            <Plus className="w-3.5 h-3.5" />
            {he ? "תזמון מנה חדשה" : "New Scheduled Batch"}
          </button>
        )}
      </div>

      {/* ================= SAVED SEND CONFIGURATIONS ================= */}
      {subTab === "configs" && (
        <div className="space-y-4">
          {editingCfg && (
            <section className="studio-card p-4 space-y-4 border-[var(--accent)]/50">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--accent)]">
                  {editingCfg.id
                    ? he ? "עריכת תבנית שליחה" : "Edit Saved Send Configuration"
                    : he ? "תבנית שליחה חדשה" : "Create Saved Send Configuration"}
                </h3>
                <button
                  onClick={() => setEditingCfg(null)}
                  className="text-xs text-[var(--text-3)] hover:text-[var(--text)] cursor-pointer"
                >
                  {he ? "ביטול" : "Cancel"}
                </button>
              </div>

              {/* Row 1: Identity, Target, Payload */}
              <div className="grid grid-cols-1 md:grid-cols-4 gap-3 text-xs">
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "שם תבנית *" : "Config Name *"}</label>
                  <input
                    value={editingCfg.name}
                    onChange={(e) => setEditingCfg({ ...editingCfg, name: e.target.value })}
                    placeholder="e.g. Fast Nokia MP4 0ms"
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "תיאור" : "Description"}</label>
                  <input
                    value={editingCfg.description ?? ""}
                    onChange={(e) => setEditingCfg({ ...editingCfg, description: e.target.value })}
                    placeholder="Optional notes..."
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "טלפון יעד (אופציונלי)" : "Target Phone (optional)"}</label>
                  <select
                    value={editingCfg.target_mac ?? ""}
                    onChange={(e) => setEditingCfg({ ...editingCfg, target_mac: e.target.value })}
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  >
                    <option value="">{he ? "השתמש ביעד הפעיל" : "Use active target"}</option>
                    {devices.map((d) => (
                      <option key={d.address} value={d.address}>
                        {d.name || d.address} ({d.address})
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "קובץ / מטען" : "Payload Source"}</label>
                  <div className="flex gap-1 mt-1">
                    <select
                      value={editingCfg.content_base64 ? "__file__" : editingCfg.synthetic_preset || "nokia_jpg"}
                      onChange={(e) => {
                        if (e.target.value === "__file__") {
                          fileInputRef.current?.click();
                        } else {
                          setEditingCfg({
                            ...editingCfg,
                            synthetic_preset: e.target.value,
                            content_base64: "",
                            file_name: "",
                          });
                        }
                      }}
                      className="studio-input flex-1 px-2 py-1.5 text-xs"
                    >
                      {PRESETS.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.label}
                        </option>
                      ))}
                      {editingCfg.content_base64 && (
                        <option value="__file__">📄 {editingCfg.file_name || "Picked file"}</option>
                      )}
                    </select>
                    <button
                      onClick={() => fileInputRef.current?.click()}
                      title="Attach local file"
                      className="px-2 py-1.5 rounded-lg bg-[var(--surface-2)] border border-[var(--border)] text-[var(--text-2)] cursor-pointer"
                    >
                      <Upload className="w-3.5 h-3.5" />
                    </button>
                    <input ref={fileInputRef} type="file" className="hidden" onChange={handlePickFileForCfg} />
                  </div>
                </div>
              </div>

              {editingCfg.synthetic_preset === "custom_bytes" && !editingCfg.content_base64 && (
                <div className="flex items-center gap-2 text-xs">
                  <span className="text-[var(--text-3)]">Custom bytes:</span>
                  <input
                    type="number"
                    min={0}
                    max={52428800}
                    value={editingCfg.synthetic_bytes ?? 32768}
                    onChange={(e) => setEditingCfg({ ...editingCfg, synthetic_bytes: Number(e.target.value) })}
                    className="studio-input w-36 px-2.5 py-1 text-xs font-mono"
                  />
                </div>
              )}

              {/* Row 2: Filename & Random Name (Independent Extension Control) */}
              <div className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-2.5 text-xs">
                <div className="flex flex-wrap items-center gap-3">
                  <label className="inline-flex items-center gap-1.5 font-semibold text-[var(--text)] cursor-pointer">
                    <input
                      type="checkbox"
                      checked={editingCfg.random_name}
                      onChange={(e) => setEditingCfg({ ...editingCfg, random_name: e.target.checked })}
                      className="accent-[var(--accent)]"
                    />
                    {he ? "שם אקראי ייחודי בכל שליחה (אותיות ומספרים)" : "Unique Random Name per Send (a-z, 0-9)"}
                  </label>

                  {editingCfg.random_name && (
                    <>
                      <label className="inline-flex items-center gap-1.5 text-[var(--text-2)]">
                        {he ? "אורך:" : "Len:"}
                        <input
                          type="number"
                          min={4}
                          max={32}
                          value={editingCfg.random_name_len ?? 8}
                          onChange={(e) => setEditingCfg({ ...editingCfg, random_name_len: Number(e.target.value) })}
                          className="studio-input w-14 px-2 py-1 text-xs font-mono"
                        />
                      </label>
                      <label className="inline-flex items-center gap-1.5 text-[var(--text-2)]">
                        {he ? "סיומת:" : "Extension:"}
                        <select
                          value={editingCfg.extension_mode ?? "omit"}
                          onChange={(e) =>
                            setEditingCfg({ ...editingCfg, extension_mode: e.target.value as ExtensionMode })
                          }
                          className="studio-input px-2 py-1 text-xs"
                        >
                          <option value="omit">{he ? "ללא סיומת" : "Omit extension (name only)"}</option>
                          <option value="auto">{he ? "אוטומטי מהקובץ" : "Match file/preset"}</option>
                          <option value="custom">{he ? "סיומת מותאמת..." : "Custom extension..."}</option>
                        </select>
                      </label>
                      {editingCfg.extension_mode === "custom" && (
                        <input
                          value={editingCfg.custom_extension ?? ""}
                          onChange={(e) => setEditingCfg({ ...editingCfg, custom_extension: e.target.value })}
                          placeholder=".mp4 / .jpg"
                          className="studio-input w-24 px-2 py-1 text-xs font-mono"
                        />
                      )}
                    </>
                  )}
                </div>
                {!editingCfg.random_name && (
                  <div>
                    <label className="text-[10px] text-[var(--text-4)]">{he ? "שם קובץ קבוע (אופציונלי)" : "Fixed Filename Override (optional)"}</label>
                    <input
                      value={editingCfg.config.name_override ?? ""}
                      onChange={(e) =>
                        setEditingCfg({ ...editingCfg, config: { ...editingCfg.config, name_override: e.target.value } })
                      }
                      placeholder="e.g. video.mp4"
                      className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                    />
                  </div>
                )}
              </div>

              {/* Row 3: Full OBEX Parameters */}
              <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5 text-xs">
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Method</label>
                  <select
                    value={editingCfg.config.method}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, method: e.target.value as SendMethod },
                      })
                    }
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
                    value={editingCfg.config.chunk_size}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, chunk_size: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Delay (ms)</label>
                  <input
                    type="number"
                    value={editingCfg.config.inter_chunk_delay_ms}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, inter_chunk_delay_ms: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Settle (ms)</label>
                  <input
                    type="number"
                    value={editingCfg.config.pre_send_delay_ms}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, pre_send_delay_ms: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Local MaxPkt</label>
                  <input
                    type="number"
                    value={editingCfg.config.local_max_packet}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, local_max_packet: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Name Encoding</label>
                  <select
                    value={editingCfg.config.name_encoding}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, name_encoding: e.target.value as NameEncoding },
                      })
                    }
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
                    value={editingCfg.config.type_header ?? ""}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, type_header: e.target.value },
                      })
                    }
                    placeholder="omit"
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Description (0x05)</label>
                  <input
                    value={editingCfg.config.description_header ?? ""}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, description_header: e.target.value },
                      })
                    }
                    placeholder="omit"
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Timeout (s)</label>
                  <input
                    type="number"
                    value={editingCfg.config.push_timeout_seconds ?? ""}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: {
                          ...editingCfg.config,
                          push_timeout_seconds: e.target.value ? Number(e.target.value) : null,
                        },
                      })
                    }
                    placeholder="auto"
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Retries</label>
                  <input
                    type="number"
                    min={1}
                    max={10}
                    value={editingCfg.config.max_retries}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, max_retries: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">Multi-File Count</label>
                  <input
                    type="number"
                    min={1}
                    max={20}
                    value={editingCfg.config.multi_file_count ?? 1}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, multi_file_count: Number(e.target.value) },
                      })
                    }
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">RFCOMM Ch</label>
                  <input
                    type="number"
                    min={0}
                    max={30}
                    value={editingCfg.config.rfcomm_channel ?? 0}
                    onChange={(e) =>
                      setEditingCfg({
                        ...editingCfg,
                        config: { ...editingCfg.config, rfcomm_channel: Number(e.target.value) },
                      })
                    }
                    placeholder="0=auto"
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  />
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-[var(--border)] text-xs">
                <div className="flex flex-wrap items-center gap-4">
                  <label className="inline-flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={editingCfg.config.include_length_header}
                      onChange={(e) =>
                        setEditingCfg({
                          ...editingCfg,
                          config: { ...editingCfg.config, include_length_header: e.target.checked },
                        })
                      }
                      className="accent-[var(--accent)]"
                    />
                    Length (0xC3)
                  </label>
                  <label className="inline-flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={Boolean(editingCfg.config.enable_srm)}
                      onChange={(e) =>
                        setEditingCfg({
                          ...editingCfg,
                          config: { ...editingCfg.config, enable_srm: e.target.checked },
                        })
                      }
                      className="accent-[var(--accent)]"
                    />
                    OBEX SRM (0x97)
                  </label>
                  <label className="inline-flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={editingCfg.config.send_disconnect}
                      onChange={(e) =>
                        setEditingCfg({
                          ...editingCfg,
                          config: { ...editingCfg.config, send_disconnect: e.target.checked },
                        })
                      }
                      className="accent-[var(--accent)]"
                    />
                    DISCONNECT (0x81)
                  </label>
                </div>

                <button
                  onClick={handleSaveConfig}
                  className="px-4 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 text-slate-950 text-xs font-bold cursor-pointer"
                >
                  {he ? "שמור תבנית" : "Save Configuration"}
                </button>
              </div>
            </section>
          )}

          {savedConfigs.length === 0 ? (
            <div className="studio-card p-8 text-center space-y-2">
              <Bookmark className="w-8 h-8 text-[var(--text-4)] mx-auto" />
              <p className="text-sm font-semibold text-[var(--text-2)]">
                {he ? "אין עדיין תבניות שליחה שמורות" : "No Saved Send Configurations Yet"}
              </p>
              <p className="text-xs text-[var(--text-4)]">
                {he
                  ? "צור תבנית מותאמת אישית עם כל פרמטרי ה-OBEX, שם אקראי ייחודי, והשתמש בה גם בתזמון מנות."
                  : "Create reusable send presets with full OBEX parameters & unique random names, then run them one-click or schedule them in batches."}
              </p>
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
              {savedConfigs.map((sc) => (
                <div key={sc.id} className="studio-card p-4 flex flex-col justify-between gap-3">
                  <div className="space-y-2">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <h3 className="text-sm font-bold text-[var(--text)]">{sc.name}</h3>
                        {sc.description && (
                          <p className="text-xs text-[var(--text-3)] mt-0.5">{sc.description}</p>
                        )}
                      </div>
                      <span className="text-[10px] font-mono px-2 py-0.5 rounded bg-[var(--surface-2)] text-[var(--text-3)]">
                        {sc.file_name || sc.synthetic_preset || "custom"}
                      </span>
                    </div>

                    <div className="flex flex-wrap gap-1.5 text-[10px] font-mono">
                      <span className="px-1.5 py-0.5 rounded bg-[var(--bg)] border border-[var(--border)] text-[var(--text-2)]">
                        {sc.config.chunk_size}B / {sc.config.inter_chunk_delay_ms}ms
                      </span>
                      <span className="px-1.5 py-0.5 rounded bg-[var(--bg)] border border-[var(--border)] text-[var(--text-2)]">
                        {sc.config.method}
                      </span>
                      {sc.random_name && (
                        <span className="px-1.5 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent)]">
                          random({sc.random_name_len || 8}ch · ext:{sc.extension_mode || "omit"}
                          {sc.extension_mode === "custom" && sc.custom_extension ? `=.${sc.custom_extension.replace(/^\./, "")}` : ""})
                        </span>
                      )}
                      {sc.target_mac && (
                        <span className="px-1.5 py-0.5 rounded bg-[var(--bg)] border border-[var(--border)] text-[var(--text-3)]">
                          {sc.target_mac}
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5 pt-2 border-t border-[var(--border)]">
                    <button
                      disabled={runningCfgId === sc.id}
                      onClick={() => handleRunConfig(sc)}
                      className="flex-1 py-1.5 px-2.5 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-50 text-slate-950 text-xs font-bold inline-flex items-center justify-center gap-1 cursor-pointer"
                    >
                      <Send className="w-3 h-3" />
                      {runningCfgId === sc.id ? (he ? "שולח..." : "Sending...") : he ? "שלח עכשיו" : "Run Now"}
                    </button>
                    <button
                      onClick={() => onLoadIntoLab(sc)}
                      title="Load into Transfer Lab"
                      className="py-1.5 px-2.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-xs text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
                    >
                      <ArrowUpRight className="w-3 h-3" /> Lab
                    </button>
                    <button
                      onClick={() => setEditingCfg({ ...sc, config: { ...sc.config } })}
                      title="Edit"
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] cursor-pointer"
                    >
                      <Edit3 className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() =>
                        setEditingCfg({
                          ...sc,
                          id: "",
                          name: `${sc.name} (Copy)`,
                          config: { ...sc.config },
                        })
                      }
                      title="Duplicate"
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] cursor-pointer"
                    >
                      <Copy className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => handleDeleteConfig(sc)}
                      title="Delete"
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--err-soft)] text-[var(--text-3)] hover:text-[var(--err)] cursor-pointer"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* ================= BATCH SCHEDULER ================= */}
      {subTab === "scheduler" && (
        <div className="space-y-4">
          {savedConfigs.length === 0 && (
            <div className="studio-card p-4 text-xs text-[var(--text-3)] flex items-center gap-2">
              <AlertCircle className="w-4 h-4 text-[var(--accent)] shrink-0" />
              {he
                ? "צור לפחות תבנית שליחה שמורה אחת כדי לבנות מנת שליחה מתוזמנת."
                : "Create at least one Saved Send Configuration first so you can add it to a scheduled batch."}
            </div>
          )}

          {editingJob && (
            <section className="studio-card p-4 space-y-4 border-[var(--accent)]/50">
              <div className="flex items-center justify-between">
                <h3 className="text-xs font-bold uppercase tracking-wider text-[var(--accent)]">
                  {editingJob.id
                    ? he ? "עריכת תזמון מנה" : "Edit Scheduled Batch"
                    : he ? "תזמון מנה חדשה" : "Create Scheduled Batch"}
                </h3>
                <button
                  onClick={() => setEditingJob(null)}
                  className="text-xs text-[var(--text-3)] hover:text-[var(--text)] cursor-pointer"
                >
                  {he ? "ביטול" : "Cancel"}
                </button>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 text-xs">
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "שם משימה *" : "Schedule Name *"}</label>
                  <input
                    value={editingJob.name}
                    onChange={(e) => setEditingJob({ ...editingJob, name: e.target.value })}
                    placeholder="e.g. Hourly Stress Batch"
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "טלפון יעד" : "Target Phone"}</label>
                  <select
                    value={editingJob.target_mac ?? ""}
                    onChange={(e) => setEditingJob({ ...editingJob, target_mac: e.target.value })}
                    className="studio-input w-full mt-1 px-2 py-1.5 text-xs font-mono"
                  >
                    <option value="">{he ? "לפי כל תבנית" : "Per saved config"}</option>
                    {devices.map((d) => (
                      <option key={d.address} value={d.address}>
                        {d.name || d.address} ({d.address})
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "מרווח בין מנות (שניות)" : "Interval (seconds)"}</label>
                  <input
                    type="number"
                    min={5}
                    value={editingJob.interval_seconds}
                    onChange={(e) => setEditingJob({ ...editingJob, interval_seconds: Number(e.target.value) })}
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "השהיה בין פריטים (ms)" : "Item Delay (ms)"}</label>
                  <input
                    type="number"
                    min={0}
                    value={editingJob.delay_between_items_ms}
                    onChange={(e) =>
                      setEditingJob({ ...editingJob, delay_between_items_ms: Number(e.target.value) })
                    }
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="text-[10px] text-[var(--text-4)]">{he ? "מקס' סבבים (0=ללא הגבלה)" : "Max Runs (0 = unlimited)"}</label>
                  <input
                    type="number"
                    min={0}
                    value={editingJob.max_runs}
                    onChange={(e) => setEditingJob({ ...editingJob, max_runs: Number(e.target.value) })}
                    className="studio-input w-full mt-1 px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
              </div>

              {/* Batch Items Builder */}
              <div className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-[var(--text-2)]">
                    {he ? "פריטים במנה (נשלחים לפי הסדר בכל סבב)" : "Batch Items (sent in order each run)"}
                  </span>
                  <button
                    disabled={savedConfigs.length === 0}
                    onClick={() =>
                      setEditingJob({
                        ...editingJob,
                        items: [
                          ...editingJob.items,
                          { saved_config_id: savedConfigs[0].id, count: 1 },
                        ],
                      })
                    }
                    className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-xs text-[var(--accent)] font-semibold inline-flex items-center gap-1 cursor-pointer"
                  >
                    <Plus className="w-3 h-3" /> {he ? "הוסף פריט" : "Add Item"}
                  </button>
                </div>

                {editingJob.items.map((item: ScheduleBatchItem, idx: number) => (
                  <div key={idx} className="flex flex-wrap items-center gap-2 text-xs">
                    <span className="text-[var(--text-4)] font-mono w-5">#{idx + 1}</span>
                    <select
                      value={item.saved_config_id}
                      onChange={(e) => {
                        const next = [...editingJob.items];
                        next[idx] = { ...next[idx], saved_config_id: e.target.value };
                        setEditingJob({ ...editingJob, items: next });
                      }}
                      className="studio-input flex-1 min-w-[180px] px-2.5 py-1.5 text-xs"
                    >
                      {savedConfigs.map((sc) => (
                        <option key={sc.id} value={sc.id}>
                          {sc.name}
                        </option>
                      ))}
                    </select>
                    <label className="inline-flex items-center gap-1.5 text-[var(--text-2)]">
                      ×
                      <input
                        type="number"
                        min={1}
                        max={100}
                        value={item.count}
                        onChange={(e) => {
                          const next = [...editingJob.items];
                          next[idx] = { ...next[idx], count: Number(e.target.value) };
                          setEditingJob({ ...editingJob, items: next });
                        }}
                        className="studio-input w-16 px-2 py-1 text-xs font-mono"
                      />
                    </label>
                    <button
                      onClick={() => {
                        const next = editingJob.items.filter((_, j) => j !== idx);
                        setEditingJob({ ...editingJob, items: next });
                      }}
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--err-soft)] text-[var(--text-3)] hover:text-[var(--err)] cursor-pointer"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>

              <div className="flex items-center justify-between pt-2 border-t border-[var(--border)] text-xs">
                <label className="inline-flex items-center gap-1.5 cursor-pointer text-[var(--text-2)]">
                  <input
                    type="checkbox"
                    checked={editingJob.stop_on_error}
                    onChange={(e) => setEditingJob({ ...editingJob, stop_on_error: e.target.checked })}
                    className="accent-[var(--accent)]"
                  />
                  {he ? "עצור תזמון במקרה של שגיאה" : "Stop schedule on first transfer error"}
                </label>

                <button
                  onClick={handleSaveJob}
                  className="px-4 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 text-slate-950 text-xs font-bold cursor-pointer"
                >
                  {he ? "שמור תזמון" : "Save Schedule"}
                </button>
              </div>
            </section>
          )}

          {schedules.length === 0 ? (
            <div className="studio-card p-8 text-center space-y-2">
              <CalendarClock className="w-8 h-8 text-[var(--text-4)] mx-auto" />
              <p className="text-sm font-semibold text-[var(--text-2)]">
                {he ? "אין משימות תזמון פעילות" : "No Scheduled Batches Yet"}
              </p>
              <p className="text-xs text-[var(--text-4)]">
                {he
                  ? "בנה מנות מותאמות אישית ממספר תבניות ושלח אותן אוטומטית במרווחי זמן קבועים."
                  : "Build custom batches from your saved configurations and send them automatically at defined intervals."}
              </p>
            </div>
          ) : (
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3.5">
              {schedules.map((job) => (
                <div key={job.id} className="studio-card p-4 space-y-3">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="flex items-center gap-2">
                        <h3 className="text-sm font-bold text-[var(--text)]">{job.name}</h3>
                        <span
                          className={`text-[10px] font-bold px-2 py-0.5 rounded-full ${
                            job.running
                              ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                              : "bg-[var(--surface-2)] text-[var(--text-3)]"
                          }`}
                        >
                          {job.running ? (he ? "פועל" : "RUNNING") : he ? "עצור" : "IDLE"}
                        </span>
                      </div>
                      <p className="text-[11px] font-mono text-[var(--text-3)] mt-0.5">
                        Every {job.interval_seconds}s · item delay {job.delay_between_items_ms}ms
                        {job.max_runs > 0 ? ` · max ${job.max_runs} runs` : " · unlimited"}
                        {job.target_mac ? ` · ${job.target_mac}` : ""}
                      </p>
                    </div>
                  </div>

                  {/* Batch items list */}
                  <div className="flex flex-wrap gap-1.5 text-[11px] font-mono">
                    {(job.items || []).map((it, idx) => (
                      <span
                        key={idx}
                        className="px-2 py-0.5 rounded bg-[var(--bg)] border border-[var(--border)] text-[var(--text-2)]"
                      >
                        {it.count}× {cfgNameById(it.saved_config_id)}
                      </span>
                    ))}
                  </div>

                  {/* Counters */}
                  <div className="grid grid-cols-3 gap-2 text-[11px] font-mono rounded-lg bg-[var(--bg)] border border-[var(--border)] p-2.5">
                    <div>
                      <div className="text-[10px] text-[var(--text-4)]">Runs</div>
                      <div className="text-[var(--text)] font-bold">{job.runs_completed}</div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--text-4)]">Sent / Failed</div>
                      <div className="text-[var(--text)] font-bold">
                        <span className="text-[var(--ok)]">{job.total_sent}</span> /{" "}
                        <span className={job.total_failed > 0 ? "text-[var(--err)]" : "text-[var(--text-3)]"}>
                          {job.total_failed}
                        </span>
                      </div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--text-4)]">Next Run</div>
                      <div className="text-[var(--accent)] truncate">
                        {job.next_run_at ? new Date(job.next_run_at).toLocaleTimeString() : "—"}
                      </div>
                    </div>
                  </div>

                  {job.last_status && (
                    <div className="text-[11px] flex items-center gap-1.5 text-[var(--text-3)]">
                      {job.last_error ? (
                        <AlertCircle className="w-3.5 h-3.5 text-[var(--err)] shrink-0" />
                      ) : (
                        <CheckCircle2 className="w-3.5 h-3.5 text-[var(--ok)] shrink-0" />
                      )}
                      <span className="truncate">
                        {job.last_status}
                        {job.last_error ? ` — ${job.last_error}` : ""}
                      </span>
                    </div>
                  )}

                  <div className="flex flex-wrap items-center gap-1.5 pt-2 border-t border-[var(--border)]">
                    <button
                      disabled={busyJobId === job.id}
                      onClick={() => handleToggleJob(job)}
                      className={`flex-1 py-1.5 px-3 rounded-lg text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer ${
                        job.running
                          ? "bg-rose-600 hover:bg-rose-500 text-white"
                          : "bg-[var(--accent)] hover:opacity-90 text-slate-950"
                      }`}
                    >
                      {job.running ? <Square className="w-3 h-3" /> : <Play className="w-3 h-3" />}
                      {job.running ? (he ? "עצור תזמון" : "Stop") : he ? "הפעל תזמון" : "Start"}
                    </button>
                    <button
                      disabled={busyJobId === job.id}
                      onClick={() => handleRunJobNow(job)}
                      className="py-1.5 px-2.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-xs text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
                    >
                      <Zap className="w-3 h-3 text-[var(--accent)]" /> {he ? "הרץ מנה עכשיו" : "Run Batch Now"}
                    </button>
                    <button
                      onClick={() => setEditingJob({ ...job, items: [...(job.items || [])] })}
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] cursor-pointer"
                    >
                      <Edit3 className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => handleDeleteJob(job)}
                      className="p-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--err-soft)] text-[var(--text-3)] hover:text-[var(--err)] cursor-pointer"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
