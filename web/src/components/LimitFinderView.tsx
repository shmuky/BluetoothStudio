import React, { useState } from "react";
import {
  Gauge,
  Play,
  CheckCircle2,
  XCircle,
  Copy,
  Smartphone,
  FileText,
  Sparkles,
} from "lucide-react";
import { api } from "../api";
import type { PhoneProfile, SweepReport } from "../types";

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
  const [running, setRunning] = useState(false);

  const runSuite = async (suite: "chunk_matrix" | "filename_ladder" | "quirks_probe") => {
    if (!targetMAC.trim()) {
      onError(he ? "בחר טלפון יעד תחילה." : "Select a target phone MAC first.");
      return;
    }
    setRunning(true);
    try {
      const rep = await api.runSweep(targetMAC.trim(), suite);
      onNotice(`Sweep ${suite} finished: ${rep.passed_steps}/${rep.total_steps} passed (peak ${rep.peak_throughput_kbps} KB/s)`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setRunning(false);
    }
  };

  const copyScorecard = (rep: SweepReport) => {
    const md = [
      `# Bluetooth Studio Limit Scorecard — ${rep.target_mac}`,
      `- Suite: \`${rep.suite}\` (${rep.passed_steps}/${rep.total_steps} passed)`,
      `- Peak Throughput: **${rep.peak_throughput_kbps} KB/s**`,
      rep.best_chunk_size ? `- Best Chunk/Delay: **${rep.best_chunk_size}B / ${rep.best_delay_ms}ms**` : "",
      rep.max_filename_chars ? `- Max Filename Length: **${rep.max_filename_chars} chars**` : "",
      "",
      "| # | Trial | Result | Speed | Duration | Note |",
      "|---|---|---|---|---|---|",
      ...rep.steps.map(
        (s) =>
          `| ${s.step} | ${s.name} | ${s.success ? "PASS" : "FAIL"} | ${s.throughput_kbps} KB/s | ${Math.round(s.duration_ms)}ms | ${s.error || "OK"} |`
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
      {/* Suite Launchers */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        {[
          {
            id: "chunk_matrix" as const,
            title: he ? "מטריצת נתחים והשהיות" : "Chunk & Pacing Matrix",
            desc: he
              ? "12 בדיקות אוטומטיות (1K–16K × 0/10/30ms) למציאת המהירות המקסימלית היציבה."
              : "12 automated trials (1KB–16KB × 0/10/30ms) to discover peak stable throughput.",
            icon: Gauge,
          },
          {
            id: "filename_ladder" as const,
            title: he ? "סולם אורך שמות קבצים" : "Filename Length Ladder",
            desc: he
              ? "בודק 16 → 32 → 40 → 64 → 96 → 128 תווים כדי למצוא את תקרת השם של הטלפון."
              : "Tests 16 → 32 → 40 → 64 → 96 → 128 char names to find the exact truncation/rejection ceiling.",
            icon: FileText,
          },
          {
            id: "quirks_probe" as const,
            title: he ? "בדיקת מוזרויות OBEX" : "OBEX Quirks Probe",
            desc: he
              ? "בודק BOM לעברית, השמטת Length 0xC3, כותרת MIME וריבוי קבצים בסשן אחד."
              : "Tests Hebrew BOM vs no-BOM, omitted Length (0xC3), MIME header, and multi-file sessions.",
            icon: Sparkles,
          },
        ].map((s) => {
          const Icon = s.icon;
          return (
            <div key={s.id} className="studio-card p-4 flex flex-col justify-between gap-3">
              <div className="space-y-1.5">
                <div className="flex items-center gap-2 text-sm font-bold text-[var(--text)]">
                  <Icon className="w-4 h-4 text-[var(--accent)]" />
                  {s.title}
                </div>
                <p className="text-xs text-[var(--text-3)] leading-relaxed">{s.desc}</p>
              </div>
              <button
                disabled={running || !targetMAC}
                onClick={() => runSuite(s.id)}
                className="w-full py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-40 text-slate-950 text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer"
              >
                <Play className="w-3.5 h-3.5" />
                {running ? (he ? "מריץ סריקת גבולות..." : "Running Sweep...") : he ? "הרץ על הטלפון הנבחר" : "Run on Target Phone"}
              </button>
            </div>
          );
        })}
      </div>

      {/* Live / Latest Scorecard */}
      {currentSweep && (
        <section className="studio-card p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                Scorecard · {currentSweep.suite} · {currentSweep.target_mac}
              </h2>
              <p className="text-xs text-[var(--text-3)] font-mono mt-0.5">
                {currentSweep.passed_steps}/{currentSweep.total_steps} passed · Peak {currentSweep.peak_throughput_kbps} KB/s
                {currentSweep.best_chunk_size ? ` · Best ${currentSweep.best_chunk_size}B / ${currentSweep.best_delay_ms}ms` : ""}
              </p>
            </div>
            <button
              onClick={() => copyScorecard(currentSweep)}
              className="px-3 py-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] text-xs text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer"
            >
              <Copy className="w-3.5 h-3.5" /> Copy Markdown
            </button>
          </div>

          <div className="overflow-x-auto rounded-xl border border-[var(--border)]">
            <table className="w-full text-xs font-mono text-left" dir="ltr">
              <thead className="bg-[var(--surface-2)] text-[var(--text-3)]">
                <tr>
                  <th className="px-3 py-2">#</th>
                  <th className="px-3 py-2">Trial</th>
                  <th className="px-3 py-2">Result</th>
                  <th className="px-3 py-2">Speed</th>
                  <th className="px-3 py-2">Duration</th>
                  <th className="px-3 py-2">Detail</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {(currentSweep.steps || []).map((st) => (
                  <tr key={st.step}>
                    <td className="px-3 py-1.5 text-[var(--text-4)]">{st.step}</td>
                    <td className="px-3 py-1.5 text-[var(--text)]">{st.name}</td>
                    <td className="px-3 py-1.5">
                      {st.success ? (
                        <span className="inline-flex items-center gap-1 text-[var(--ok)]">
                          <CheckCircle2 className="w-3.5 h-3.5" /> PASS
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 text-[var(--err)]">
                          <XCircle className="w-3.5 h-3.5" /> FAIL
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-1.5">{st.throughput_kbps} KB/s</td>
                    <td className="px-3 py-1.5">{Math.round(st.duration_ms)}ms</td>
                    <td className="px-3 py-1.5 text-[var(--text-3)] font-sans">{st.error || "OK"}</td>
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
            Run a transfer or sweep to automatically build and save a capability profile for each phone MAC.
          </p>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {profiles.map((p) => (
              <div key={p.mac} className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 space-y-1.5">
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
                  <span>Best Chunk: {p.best_chunk_size || "—"}B</span>
                  <span>Max Name: {p.max_filename_chars || "—"} ch</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
};
