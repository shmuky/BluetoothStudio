import React, { useState } from "react";
import {
  Gauge,
  Play,
  Square,
  CheckCircle2,
  XCircle,
  Copy,
  Smartphone,
  FileText,
  Sparkles,
  Type,
  HardDrive,
  Zap,
} from "lucide-react";
import { api } from "../api";
import type { PhoneProfile, SweepReport } from "../types";

type SuiteID =
  | "filename_escalate"
  | "charset_probe"
  | "speed_tuner"
  | "size_escalate"
  | "srm_probe"
  | "crash_hunter"
  | "chunk_matrix"
  | "quirks_probe";

interface Props {
  he: boolean;
  targetMAC: string;
  sweeps: SweepReport[];
  activeSweep: SweepReport | null;
  profiles: PhoneProfile[];
  onSelectTarget: (mac: string) => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}

export const LimitFinderView: React.FC<Props> = ({
  he,
  targetMAC,
  sweeps,
  activeSweep,
  profiles,
  onSelectTarget,
  onError,
  onNotice,
}) => {
  const [running, setRunning] = useState<SuiteID | null>(null);

  const activeProfile = profiles.find((p) => p.mac === targetMAC);

  const runSuite = async (suite: SuiteID) => {
    if (!targetMAC.trim()) {
      onError(he ? "בחר טלפון יעד תחילה." : "Select a target phone MAC first.");
      return;
    }
    setRunning(suite);
    try {
      const rep = await api.runSweep(targetMAC.trim(), suite);
      onNotice(
        `${suite} complete: ${rep.passed_steps}/${rep.total_steps} passed` +
          (rep.limit_reached ? ` · ${rep.limit_reached}` : "")
      );
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setRunning(null);
    }
  };

  const copyScorecard = (rep: SweepReport) => {
    const md = [
      `# Bluetooth Studio Limit Scorecard — ${rep.target_mac}`,
      `- Suite: \`${rep.suite}\` (${rep.passed_steps}/${rep.total_steps} passed)`,
      rep.crash_culprit ? `- **CRASH CULPRIT**: **${rep.crash_culprit}**` : "",
      rep.limit_reached ? `- Result: **${rep.limit_reached}**` : "",
      rep.negotiated_max_packet ? `- Phone Negotiated MaxPacket: **${rep.negotiated_max_packet} B**` : "",
      rep.peak_throughput_kbps > 0 ? `- Peak Throughput: **${rep.peak_throughput_kbps} KB/s**` : "",
      rep.best_chunk_size ? `- Best Chunk/Delay: **${rep.best_chunk_size}B / ${rep.best_delay_ms ?? 0}ms**` : "",
      rep.max_filename_chars ? `- Max Filename Length: **${rep.max_filename_chars} chars**` : "",
      rep.max_file_bytes ? `- Max Tested File Size: **${Math.round(rep.max_file_bytes / 1024)} KB**` : "",
      rep.allowed_chars && rep.allowed_chars.length > 0 ? `- Allowed Chars: ${rep.allowed_chars.join(", ")}` : "",
      rep.blocked_chars && Object.keys(rep.blocked_chars).length > 0
        ? `- Blocked Chars: ${Object.keys(rep.blocked_chars).join(", ")}`
        : "",
      "",
      "| # | Trial | Result | Speed | Data Speed | Duration | Note |",
      "|---|---|---|---|---|---|---|",
      ...rep.steps.map(
        (s) =>
          `| ${s.step} | ${s.name} | ${s.crash_detected ? "CRASH" : s.success ? "PASS" : "FAIL"} | ${s.throughput_kbps} KB/s | ${
            s.data_throughput_kbps ? `${s.data_throughput_kbps} KB/s` : "—"
          } | ${Math.round(s.duration_ms)}ms | ${s.srm_negotiated ? "SRM ON · " : ""}${
            s.post_ping_alive !== undefined ? `ping=${s.post_ping_alive ? `${Math.round(s.post_ping_ms || 0)}ms` : "DEAD"} · ` : ""
          }${s.error || "OK"} |`
      ),
    ]
      .filter(Boolean)
      .join("\n");
    navigator.clipboard.writeText(md);
    onNotice("Copied Markdown scorecard to clipboard.");
  };

  const currentSweep = activeSweep || sweeps[0] || null;

  return (
    <div className="space-y-5">
      {/* Adaptive Escalators (Auto-Run from Last Success Until Limit) */}
      <div className="space-y-2.5">
        <div className="flex items-center justify-between">
          <div>
            <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
              {he
                ? "בדיקות גבול אוטומטיות (ממשיכות מההצלחה האחרונה עד לשבירה)"
                : "Adaptive Auto-Limit Escalators (Resumes from Last Success Until Breaking Point)"}
            </h2>
            {activeProfile && (
              <p className="text-[11px] font-mono text-[var(--text-3)] mt-0.5">
                {targetMAC}: MaxPkt {activeProfile.negotiated_max_packet || "—"}B · Peak{" "}
                {activeProfile.peak_throughput_kbps || 0} KB/s · MaxName {activeProfile.max_filename_chars || "—"}ch · MaxFile{" "}
                {activeProfile.max_file_bytes ? `${Math.round(activeProfile.max_file_bytes / 1024)}KB` : "—"}
              </p>
            )}
          </div>
          {running && (
            <button
              onClick={() => api.abortTransfer()}
              className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-bold inline-flex items-center gap-1.5 cursor-pointer"
            >
              <Square className="w-3.5 h-3.5" /> {he ? "עצור בדיקה" : "Stop Sweep"}
            </button>
          )}
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3.5">
          {[
            {
              id: "filename_escalate" as SuiteID,
              title: he ? "מציאת אורך שם מדויק" : "Exact Filename Length",
              sub: activeProfile?.max_filename_chars
                ? `Resumes from ${activeProfile.max_filename_chars} chars → binary searches exact ceiling`
                : "Escalates 64 → 1024 chars, then binary-searches to exact 1-char limit",
              icon: FileText,
            },
            {
              id: "charset_probe" as SuiteID,
              title: he ? "מפת תווים מותרים/חסומים" : "Allowed/Blocked Charset",
              sub: "Tests ? * : / \\ < > | \" \\n ! @ # $ % & Hebrew Arabic Emoji",
              icon: Type,
            },
            {
              id: "speed_tuner" as SuiteID,
              title: he ? "מאיץ מהירות אדפטיבי" : "Adaptive Speed Finder",
              sub: "Probes MaxPacket ceiling, escalates 64KB→4MB @ 0ms until speed plateaus (<3%) or fails, then finds min safe delay",
              icon: Zap,
            },
            {
              id: "size_escalate" as SuiteID,
              title: he ? "מאתר גודל קובץ מקסימלי" : "File Size Escalator",
              sub: activeProfile?.max_file_bytes
                ? `Resumes above ${Math.round(activeProfile.max_file_bytes / 1024)}KB at 0ms speed`
                : "Escalates 100KB → 8MB at 0ms speed until phone rejects",
              icon: HardDrive,
            },
          ].map((s) => {
            const Icon = s.icon;
            const isThis = running === s.id;
            return (
              <div key={s.id} className="studio-card p-4 flex flex-col justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex items-center gap-2 text-sm font-bold text-[var(--text)]">
                    <Icon className="w-4 h-4 text-[var(--accent)]" />
                    {s.title}
                  </div>
                  <p className="text-xs text-[var(--text-3)] leading-relaxed">{s.sub}</p>
                </div>
                <button
                  disabled={Boolean(running) || !targetMAC}
                  onClick={() => runSuite(s.id)}
                  className="w-full py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-40 text-slate-950 text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer"
                >
                  <Play className="w-3.5 h-3.5" />
                  {isThis ? (he ? "מריץ..." : "Running...") : he ? "הרץ אוטומטית" : "Auto-Run"}
                </button>
              </div>
            );
          })}
        </div>

        {/* Classic Matrix, SRM Probe, Crash Hunter & Quirks quick triggers */}
        <div className="flex flex-wrap gap-2">
          <button
            disabled={Boolean(running) || !targetMAC}
            onClick={() => runSuite("crash_hunter")}
            className="px-3 py-1.5 rounded-lg bg-[var(--err-soft)] hover:opacity-90 border border-[var(--err)]/40 text-xs text-[var(--err)] font-semibold inline-flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          >
            <XCircle className="w-3.5 h-3.5" /> Crash Hunter (Stop-on-Crash + OBEX Ping)
          </button>
          <button
            disabled={Boolean(running) || !targetMAC}
            onClick={() => runSuite("srm_probe")}
            className="px-3 py-1.5 rounded-lg bg-[var(--accent-soft)] hover:opacity-90 border border-[var(--accent)]/40 text-xs text-[var(--accent)] font-semibold inline-flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          >
            <Zap className="w-3.5 h-3.5" /> OBEX SRM Speed Probe (256KB · 0x97=0x01)
          </button>
          <button
            disabled={Boolean(running) || !targetMAC}
            onClick={() => runSuite("chunk_matrix")}
            className="px-3 py-1.5 rounded-lg bg-[var(--surface)] hover:bg-[var(--surface-2)] border border-[var(--border)] text-xs text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          >
            <Gauge className="w-3.5 h-3.5 text-[var(--accent)]" /> Chunk Matrix (12 trials)
          </button>
          <button
            disabled={Boolean(running) || !targetMAC}
            onClick={() => runSuite("quirks_probe")}
            className="px-3 py-1.5 rounded-lg bg-[var(--surface)] hover:bg-[var(--surface-2)] border border-[var(--border)] text-xs text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer disabled:opacity-40"
          >
            <Sparkles className="w-3.5 h-3.5 text-[var(--accent)]" /> OBEX Quirks Probe (BOM / Length / MIME / Multi)
          </button>
        </div>
      </div>

      {/* Live / Latest Scorecard */}
      {currentSweep && (
        <section className="studio-card p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                Scorecard · {currentSweep.suite} · {currentSweep.target_mac}
              </h2>
              <p className="text-xs text-[var(--text-2)] font-mono mt-0.5">
                {currentSweep.passed_steps}/{currentSweep.total_steps} passed
                {currentSweep.negotiated_max_packet ? ` · Phone MaxPkt ${currentSweep.negotiated_max_packet}B` : ""}
                {currentSweep.peak_throughput_kbps > 0 ? ` · Peak ${currentSweep.peak_throughput_kbps} KB/s` : ""}
                {currentSweep.best_chunk_size ? ` (${currentSweep.best_chunk_size}B / ${currentSweep.best_delay_ms ?? 0}ms)` : ""}
              </p>
              {currentSweep.limit_reached && (
                <p className={`text-xs font-semibold mt-1 ${currentSweep.crash_culprit ? "text-[var(--err)]" : "text-[var(--ok)]"}`}>
                  {currentSweep.limit_reached}
                </p>
              )}
            </div>
            <button
              onClick={() => copyScorecard(currentSweep)}
              className="px-3 py-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] text-xs text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer"
            >
              <Copy className="w-3.5 h-3.5" /> Copy Markdown
            </button>
          </div>

          {/* Character Map Visual Grid when charset_probe ran */}
          {((currentSweep.allowed_chars && currentSweep.allowed_chars.length > 0) ||
            (currentSweep.blocked_chars && Object.keys(currentSweep.blocked_chars).length > 0)) && (
            <div className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-2">
              <div className="text-[11px] font-semibold text-[var(--text-2)]">Filename Character Map</div>
              <div className="flex flex-wrap gap-1.5">
                {(currentSweep.allowed_chars || []).map((ch) => (
                  <span key={`ok-${ch}`} className="px-2 py-0.5 rounded-md bg-[var(--ok-soft)] text-[var(--ok)] text-xs font-mono">
                    ✓ {ch}
                  </span>
                ))}
                {Object.entries(currentSweep.blocked_chars || {}).map(([ch, err]) => (
                  <span
                    key={`err-${ch}`}
                    title={err}
                    className="px-2 py-0.5 rounded-md bg-[var(--err-soft)] text-[var(--err)] text-xs font-mono"
                  >
                    ✗ {ch}
                  </span>
                ))}
              </div>
            </div>
          )}

          <div className="overflow-x-auto rounded-xl border border-[var(--border)] max-h-[340px] overflow-y-auto">
            <table className="w-full text-xs font-mono text-left" dir="ltr">
              <thead className="bg-[var(--surface-2)] text-[var(--text-3)] sticky top-0">
                <tr>
                  <th className="px-3 py-2">#</th>
                  <th className="px-3 py-2">Trial</th>
                  <th className="px-3 py-2">Result</th>
                  <th className="px-3 py-2">Speed</th>
                  <th className="px-3 py-2">Data Speed</th>
                  <th className="px-3 py-2">Duration</th>
                  <th className="px-3 py-2">Detail</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {(currentSweep.steps || []).map((st) => (
                  <tr key={st.step} className={st.crash_detected ? "bg-[var(--err-soft)]/50" : ""}>
                    <td className="px-3 py-1.5 text-[var(--text-4)]">{st.step}</td>
                    <td className="px-3 py-1.5 text-[var(--text)]">{st.name}</td>
                    <td className="px-3 py-1.5">
                      {st.crash_detected ? (
                        <span className="inline-flex items-center gap-1 text-[var(--err)] font-bold">
                          <XCircle className="w-3.5 h-3.5" /> CRASH
                        </span>
                      ) : st.success ? (
                        <span className="inline-flex items-center gap-1 text-[var(--ok)]">
                          <CheckCircle2 className="w-3.5 h-3.5" /> PASS
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 text-[var(--err)]">
                          <XCircle className="w-3.5 h-3.5" /> FAIL
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-1.5">{st.throughput_kbps > 0 ? `${st.throughput_kbps} KB/s` : "—"}</td>
                    <td className="px-3 py-1.5 text-[var(--accent)]">
                      {st.data_throughput_kbps && st.data_throughput_kbps > 0 ? `${st.data_throughput_kbps} KB/s` : "—"}
                    </td>
                    <td className="px-3 py-1.5">{Math.round(st.duration_ms)}ms</td>
                    <td className="px-3 py-1.5 text-[var(--text-3)] font-sans">
                      {st.srm_negotiated ? "SRM ON · " : ""}
                      {st.post_ping_alive !== undefined
                        ? `ping ${st.post_ping_alive ? `${Math.round(st.post_ping_ms || 0)}ms` : "DEAD"}${
                            st.reboot_recovery_s ? ` (rebooted ${st.reboot_recovery_s}s)` : ""
                          } · `
                        : ""}
                      {st.error || "OK"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Saved Per-Phone Profiles */}
      <section className="studio-card p-4 space-y-3">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)] flex items-center gap-1.5">
          <Smartphone className="w-3.5 h-3.5" />
          {he ? `פרופילי טלפונים שמורים (${profiles.length})` : `Saved Phone Capability Profiles (${profiles.length})`}
        </h2>
        {profiles.length === 0 ? (
          <p className="text-xs text-[var(--text-4)]">
            Every transfer and auto-test automatically builds a saved profile for each phone MAC.
          </p>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {profiles.map((p) => (
              <div key={p.mac} className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="font-mono text-xs font-bold text-[var(--accent)]">{p.mac}</span>
                  <button
                    onClick={() => onSelectTarget(p.mac)}
                    className="text-[11px] px-2 py-0.5 rounded bg-[var(--surface-2)] text-[var(--text-2)] cursor-pointer"
                  >
                    Select
                  </button>
                </div>
                <div className="grid grid-cols-2 gap-1 text-[11px] font-mono text-[var(--text-3)]">
                  <span>MaxPkt: {p.negotiated_max_packet || "—"}B</span>
                  <span>Peak: {p.peak_throughput_kbps || 0} KB/s</span>
                  <span>Best: {p.best_chunk_size || "—"}B / {p.best_delay_ms ?? 0}ms</span>
                  <span>MaxName: {p.max_filename_chars || "—"}ch</span>
                </div>
                {p.blocked_chars && Object.keys(p.blocked_chars).length > 0 && (
                  <div className="text-[10px] font-mono text-[var(--err)]">
                    Blocked: {Object.keys(p.blocked_chars).join(" ")}
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
};
