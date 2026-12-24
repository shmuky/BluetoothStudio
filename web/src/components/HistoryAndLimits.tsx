import React, { useEffect, useState } from "react";
import { CheckCircle2, XCircle, Copy, Play, Bot, User } from "lucide-react";
import { api } from "../api";
import type { ActivityEntry, CapabilityItem, ExperimentRecord, SendConfig } from "../types";

export const ExperimentHistoryView: React.FC<{
  experiments: ExperimentRecord[];
  onReplayConfig: (cfg: SendConfig, mac: string) => void;
}> = ({ experiments, onReplayConfig }) => {
  const [expanded, setExpanded] = useState<string | null>(null);

  if (experiments.length === 0) {
    return (
      <div className="studio-card p-8 text-center text-sm text-[var(--text-3)]">
        No transfer experiments recorded yet. Run a push from the Transfer Lab or via{" "}
        <code className="text-[var(--accent)]">btstudio send</code>.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {experiments.map((exp) => {
        const r = exp.report;
        const open = expanded === exp.id;
        return (
          <div key={exp.id} className="studio-card p-4 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 flex-wrap">
                {r.success ? (
                  <CheckCircle2 className="w-4 h-4 text-[var(--ok)]" />
                ) : (
                  <XCircle className="w-4 h-4 text-[var(--err)]" />
                )}
                <span className="font-mono text-sm font-semibold text-[var(--text)]">{r.file_name_sent}</span>
                <span className="text-[11px] px-2 py-0.5 rounded bg-[var(--surface-2)] text-[var(--text-2)] font-mono">
                  {r.config.method}
                </span>
                <span className="text-[11px] px-2 py-0.5 rounded bg-[var(--accent-soft)] text-[var(--accent)]">
                  {exp.actor}
                </span>
                {exp.label && <span className="text-xs text-[var(--warn)]">{exp.label}</span>}
              </div>
              <div className="flex items-center gap-2 text-xs font-mono text-[var(--text-3)]">
                <span>
                  {r.payload_bytes}B · {r.config.chunk_size}B / {r.config.inter_chunk_delay_ms}ms ·{" "}
                  {r.avg_throughput_kbps} KB/s
                </span>
                <button
                  onClick={() => onReplayConfig(r.config, r.target_mac)}
                  className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--accent)] font-sans inline-flex items-center gap-1 cursor-pointer"
                >
                  <Play className="w-3 h-3" /> Load
                </button>
                <button
                  onClick={() => setExpanded(open ? null : exp.id)}
                  className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] font-sans cursor-pointer"
                >
                  {open ? "Hide" : `Packets (${r.packets?.length ?? 0})`}
                </button>
              </div>
            </div>
            {exp.intent && <p className="text-xs text-[var(--text-3)]">Intent: {exp.intent}</p>}
            {r.error && <p className="text-xs text-[var(--err)] font-mono">{r.error}</p>}
            {open && (
              <div className="mt-2 overflow-x-auto rounded-xl border border-[var(--border)]">
                <table className="w-full text-[11px] font-mono text-left" dir="ltr">
                  <thead className="bg-[var(--surface-2)] text-[var(--text-3)]">
                    <tr>
                      <th className="px-2.5 py-1.5">#</th>
                      <th className="px-2.5 py-1.5">Phase</th>
                      <th className="px-2.5 py-1.5">Wire</th>
                      <th className="px-2.5 py-1.5">Body</th>
                      <th className="px-2.5 py-1.5">Response</th>
                      <th className="px-2.5 py-1.5">ACK ms</th>
                      <th className="px-2.5 py-1.5">KB/s</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border)]">
                    {(r.packets || []).map((p) => (
                      <tr key={p.index}>
                        <td className="px-2.5 py-1 text-[var(--text-4)]">{p.index}</td>
                        <td className="px-2.5 py-1 text-[var(--accent)]">{p.phase}</td>
                        <td className="px-2.5 py-1">{p.wire_bytes}B</td>
                        <td className="px-2.5 py-1">{p.body_bytes}B</td>
                        <td className="px-2.5 py-1">{p.response_name}</td>
                        <td className="px-2.5 py-1">{p.ack_wait_ms.toFixed(1)}</td>
                        <td className="px-2.5 py-1">{p.throughput_kbps}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
};

export const KnowledgeBaseView: React.FC<{ items: CapabilityItem[] }> = ({ items }) => {
  const [filter, setFilter] = useState<string>("all");
  const filtered = filter === "all" ? items : items.filter((i) => i.category === filter);

  const badgeStyle = (status: CapabilityItem["status"]) => {
    if (status === "confirmed") return "bg-[var(--ok-soft)] text-[var(--ok)]";
    if (status === "unsupported") return "bg-[var(--err-soft)] text-[var(--err)]";
    return "bg-[var(--warn-soft)] text-[var(--warn)]";
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2">
        {[
          ["all", "All Findings"],
          ["supported", "Supported"],
          ["unsupported", "Unsupported (Excluded)"],
          ["quirk", "Hardware Quirks"],
          ["limit", "Limits"],
          ["os_difference", "Windows vs Ubuntu"],
        ].map(([k, lbl]) => (
          <button
            key={k}
            onClick={() => setFilter(k)}
            className={`px-3 py-1.5 rounded-lg text-xs font-medium border cursor-pointer ${
              filter === k
                ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                : "bg-[var(--surface)] border-[var(--border)] text-[var(--text-3)]"
            }`}
          >
            {lbl}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {filtered.map((item) => (
          <div key={item.title} className="studio-card p-4 space-y-2">
            <div className="flex items-start justify-between gap-2">
              <h3 className="text-sm font-semibold text-[var(--text)]">{item.title}</h3>
              <span className={`text-[10px] px-2 py-0.5 rounded-full font-semibold shrink-0 ${badgeStyle(item.status)}`}>
                {item.status}
              </span>
            </div>
            <p className="text-xs text-[var(--text-2)] leading-relaxed">{item.details}</p>
            <p className="text-[11px] font-mono text-[var(--text-4)]">Source: {item.source}</p>
          </div>
        ))}
      </div>
    </div>
  );
};

export const AgentActivityView: React.FC<{
  activity: ActivityEntry[];
  onNotice: (msg: string) => void;
}> = ({ activity, onNotice }) => {
  const [guide, setGuide] = useState("");

  useEffect(() => {
    api.agentGuide().then(setGuide).catch(() => {});
  }, []);

  const copyGuide = () => {
    navigator.clipboard.writeText(guide);
    onNotice("Copied IronHost Agent Control Guide to clipboard.");
  };

  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <div className="xl:col-span-6 studio-card p-4 space-y-3">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
          Live User & IronHost Agent Activity Feed
        </h2>
        <div className="space-y-2 max-h-[540px] overflow-y-auto">
          {activity.length === 0 ? (
            <p className="text-xs text-[var(--text-4)] py-4">No activity recorded yet.</p>
          ) : (
            activity.map((a) => (
              <div key={a.id} className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 text-xs space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    {a.actor === "user" ? (
                      <User className="w-3.5 h-3.5 text-[var(--text-4)]" />
                    ) : (
                      <Bot className="w-3.5 h-3.5 text-[var(--accent)]" />
                    )}
                    <span className="font-semibold text-[var(--text)]">{a.actor}</span>
                    <span className="text-[var(--text-4)]">via {a.source}</span>
                    <span className="font-mono text-[var(--accent)]">{a.action}</span>
                  </div>
                  <span
                    className={`px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase ${
                      a.status === "ok"
                        ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                        : a.status === "error" || a.status === "blocked"
                        ? "bg-[var(--err-soft)] text-[var(--err)]"
                        : "bg-[var(--accent-soft)] text-[var(--accent)]"
                    }`}
                  >
                    {a.status}
                  </span>
                </div>
                {a.intent && <p className="text-[var(--text-2)]">Intent: &ldquo;{a.intent}&rdquo;</p>}
                {a.summary && <p className="text-[var(--text-3)] font-mono text-[11px]">{a.summary}</p>}
              </div>
            ))
          )}
        </div>
      </div>

      <div className="xl:col-span-6 studio-card p-4 space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
            IronHost Agent CLI Reference
          </h2>
          <button
            onClick={copyGuide}
            className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-xs text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
          >
            <Copy className="w-3.5 h-3.5" /> Copy Guide
          </button>
        </div>
        <pre className="rounded-xl bg-[var(--bg)] border border-[var(--border)] p-3 text-[11px] font-mono text-[var(--text-2)] overflow-x-auto max-h-[470px] overflow-y-auto whitespace-pre-wrap" dir="ltr">
          {guide || "Loading agent guide..."}
        </pre>
      </div>
    </div>
  );
};
