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
      <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-8 text-center text-sm text-slate-400">
        No transfer experiments recorded yet. Run a push from the Transfer Lab or via{" "}
        <code className="text-sky-400">btstudio send</code>.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {experiments.map((exp) => {
        const r = exp.report;
        const open = expanded === exp.id;
        return (
          <div key={exp.id} className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {r.success ? (
                  <CheckCircle2 className="w-4 h-4 text-emerald-400" />
                ) : (
                  <XCircle className="w-4 h-4 text-rose-400" />
                )}
                <span className="font-mono text-sm font-semibold text-slate-100">{r.file_name_sent}</span>
                <span className="text-xs px-2 py-0.5 rounded bg-slate-800 text-slate-300 font-mono">
                  {r.config.method}
                </span>
                <span className="text-xs px-2 py-0.5 rounded bg-sky-500/15 text-sky-300">
                  {exp.actor}
                </span>
                {exp.label && <span className="text-xs text-amber-300">{exp.label}</span>}
              </div>
              <div className="flex items-center gap-2 text-xs font-mono text-slate-400">
                <span>
                  {r.payload_bytes}B · chunk {r.config.chunk_size}B · delay {r.config.inter_chunk_delay_ms}ms ·{" "}
                  {r.avg_throughput_kbps} KB/s
                </span>
                <button
                  onClick={() => onReplayConfig(r.config, r.target_mac)}
                  className="px-2 py-1 rounded bg-slate-800 hover:bg-slate-700 text-sky-300 font-sans inline-flex items-center gap-1"
                >
                  <Play className="w-3 h-3" /> Load in Lab
                </button>
                <button
                  onClick={() => setExpanded(open ? null : exp.id)}
                  className="px-2 py-1 rounded bg-slate-800 hover:bg-slate-700 text-slate-200 font-sans"
                >
                  {open ? "Hide Trace" : `Packets (${r.packets?.length ?? 0})`}
                </button>
              </div>
            </div>
            {exp.intent && <p className="text-xs text-slate-400">Intent: {exp.intent}</p>}
            {r.error && <p className="text-xs text-rose-400 font-mono">{r.error}</p>}
            {open && (
              <div className="mt-2 overflow-x-auto rounded-lg border border-slate-800">
                <table className="w-full text-[11px] font-mono text-left">
                  <thead className="bg-slate-950 text-slate-400">
                    <tr>
                      <th className="px-2 py-1.5">#</th>
                      <th className="px-2 py-1.5">Phase</th>
                      <th className="px-2 py-1.5">Wire</th>
                      <th className="px-2 py-1.5">Body</th>
                      <th className="px-2 py-1.5">Response</th>
                      <th className="px-2 py-1.5">ACK ms</th>
                      <th className="px-2 py-1.5">KB/s</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/70">
                    {(r.packets || []).map((p) => (
                      <tr key={p.index}>
                        <td className="px-2 py-1 text-slate-500">{p.index}</td>
                        <td className="px-2 py-1 text-sky-300">{p.phase}</td>
                        <td className="px-2 py-1">{p.wire_bytes}B</td>
                        <td className="px-2 py-1">{p.body_bytes}B</td>
                        <td className="px-2 py-1">{p.response_name}</td>
                        <td className="px-2 py-1">{p.ack_wait_ms.toFixed(1)}</td>
                        <td className="px-2 py-1">{p.throughput_kbps}</td>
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
    if (status === "confirmed") return "bg-emerald-500/15 text-emerald-300 border-emerald-500/30";
    if (status === "unsupported") return "bg-rose-500/15 text-rose-300 border-rose-500/30";
    return "bg-amber-500/15 text-amber-300 border-amber-500/30";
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
            className={`px-3 py-1.5 rounded-lg text-xs font-medium border ${
              filter === k
                ? "bg-sky-500/20 border-sky-500 text-sky-300"
                : "bg-slate-900 border-slate-800 text-slate-400"
            }`}
          >
            {lbl}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {filtered.map((item) => (
          <div key={item.title} className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-2">
            <div className="flex items-start justify-between gap-2">
              <h3 className="text-sm font-semibold text-slate-100">{item.title}</h3>
              <span className={`text-[11px] px-2 py-0.5 rounded-full border shrink-0 ${badgeStyle(item.status)}`}>
                {item.status}
              </span>
            </div>
            <p className="text-xs text-slate-300 leading-relaxed">{item.details}</p>
            <p className="text-[11px] font-mono text-slate-500">Source: {item.source}</p>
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
      <div className="xl:col-span-6 rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
        <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
          Live User & IronHost Agent Activity Feed
        </h2>
        <div className="space-y-2 max-h-[540px] overflow-y-auto">
          {activity.length === 0 ? (
            <p className="text-xs text-slate-500 py-4">No activity recorded yet.</p>
          ) : (
            activity.map((a) => (
              <div key={a.id} className="rounded-lg bg-slate-950 border border-slate-800 p-3 text-xs space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    {a.actor === "user" ? (
                      <User className="w-3.5 h-3.5 text-slate-400" />
                    ) : (
                      <Bot className="w-3.5 h-3.5 text-sky-400" />
                    )}
                    <span className="font-semibold text-slate-200">{a.actor}</span>
                    <span className="text-slate-500">via {a.source}</span>
                    <span className="font-mono text-sky-300">{a.action}</span>
                  </div>
                  <span
                    className={`px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase ${
                      a.status === "ok"
                        ? "bg-emerald-500/15 text-emerald-300"
                        : a.status === "error" || a.status === "blocked"
                        ? "bg-rose-500/15 text-rose-300"
                        : "bg-sky-500/15 text-sky-300"
                    }`}
                  >
                    {a.status}
                  </span>
                </div>
                {a.intent && <p className="text-slate-300">Intent: &ldquo;{a.intent}&rdquo;</p>}
                {a.summary && <p className="text-slate-400 font-mono text-[11px]">{a.summary}</p>}
              </div>
            ))
          )}
        </div>
      </div>

      <div className="xl:col-span-6 rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
            IronHost Agent CLI Reference
          </h2>
          <button
            onClick={copyGuide}
            className="px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-xs text-slate-200 inline-flex items-center gap-1"
          >
            <Copy className="w-3.5 h-3.5" /> Copy Guide
          </button>
        </div>
        <p className="text-xs text-slate-400">
          Any AI agent controlling this machine via <strong>IronHost</strong> can invoke <code className="text-sky-400">btstudio</code> commands directly. Every change and OBEX packet is streamed live to this UI.
        </p>
        <pre className="rounded-lg bg-slate-950 border border-slate-800 p-3 text-[11px] font-mono text-slate-300 overflow-x-auto max-h-[470px] overflow-y-auto whitespace-pre-wrap">
          {guide || "Loading agent guide..."}
        </pre>
      </div>
    </div>
  );
};
