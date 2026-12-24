import React, { useEffect, useState } from "react";
import {
  Bluetooth,
  Lock,
  Unlock,
  DownloadCloud,
  Activity,
  FlaskConical,
  Link2,
  History,
  BookOpen,
  Bot,
  AlertCircle,
  CheckCircle2,
} from "lucide-react";
import { api } from "./api";
import { TransferLab } from "./components/TransferLab";
import { PairingPanel } from "./components/PairingPanel";
import {
  AgentActivityView,
  ExperimentHistoryView,
  KnowledgeBaseView,
} from "./components/HistoryAndLimits";
import type {
  ActivityEntry,
  ExperimentRecord,
  PacketTrace,
  SendConfig,
  StateSnapshot,
  UpdateCheckResult,
} from "./types";

type Tab = "lab" | "pairing" | "history" | "limits" | "agent";

export default function App() {
  const [state, setState] = useState<StateSnapshot | null>(null);
  const [tab, setTab] = useState<Tab>("lab");
  const [targetMAC, setTargetMAC] = useState("");
  const [livePackets, setLivePackets] = useState<PacketTrace[]>([]);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [noticeMsg, setNoticeMsg] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateCheckResult | null>(null);
  const [checkingUpdate, setCheckingUpdate] = useState(false);

  const loadState = async () => {
    try {
      const raw = await api.status();
      const snap: StateSnapshot = {
        ...raw,
        paired_devices: raw.paired_devices ?? [],
        discovered_devices: raw.discovered_devices ?? [],
        recent_activity: raw.recent_activity ?? [],
        experiments: raw.experiments ?? [],
        inbound_files: raw.inbound_files ?? [],
        knowledge_base: raw.knowledge_base ?? [],
      };
      setState(snap);
      if (!targetMAC && snap.paired_devices.length > 0) {
        setTargetMAC(snap.paired_devices[0].address);
      }
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  useEffect(() => {
    loadState();

    // Live SSE synchronization so IronHost agent CLI commands immediately appear in the UI
    const es = new EventSource("/api/events");
    es.addEventListener("config", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, config: ev.payload } : prev));
    });
    es.addEventListener("adapter", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, adapter: ev.payload } : prev));
    });
    es.addEventListener("paired", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, paired_devices: ev.payload } : prev));
    });
    es.addEventListener("discovered", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, discovered_devices: ev.payload } : prev));
    });
    es.addEventListener("agent_lock", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, agent_locked: ev.payload.agent_locked } : prev));
    });
    es.addEventListener("transfer_status", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      if (ev.payload.active && ev.payload.packets_sent === 0) {
        setLivePackets([]);
      }
      setState((prev) => (prev ? { ...prev, active_transfer: ev.payload } : prev));
    });
    es.addEventListener("packet", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setLivePackets((prev) => [...prev, ev.payload as PacketTrace]);
    });
    es.addEventListener("experiment", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      const rec = ev.payload as ExperimentRecord;
      setState((prev) => (prev ? { ...prev, experiments: [rec, ...prev.experiments] } : prev));
    });
    es.addEventListener("activity", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      const entry = ev.payload as ActivityEntry;
      setState((prev) =>
        prev ? { ...prev, recent_activity: [entry, ...prev.recent_activity].slice(0, 100) } : prev
      );
    });
    es.addEventListener("receiver", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, receiver_running: ev.payload.running } : prev));
    });
    es.addEventListener("inbound_file", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, inbound_files: [ev.payload, ...prev.inbound_files] } : prev));
    });
    es.addEventListener("autopair", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, auto_pair: ev.payload } : prev));
    });

    return () => es.close();
  }, []);

  const handleConfigChange = async (cfg: SendConfig) => {
    setState((prev) => (prev ? { ...prev, config: cfg } : prev));
    try {
      await api.updateConfig(cfg);
    } catch {
      // ignore transient edit debounce
    }
  };

  const handleToggleLock = async () => {
    if (!state) return;
    try {
      await api.setAgentLock(!state.agent_locked);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const res = await api.checkUpdate();
      setUpdateInfo(res);
      if (res.error) {
        setNoticeMsg(`Update check (${res.channel}): ${res.error}`);
      } else if (res.update_available) {
        setNoticeMsg(`Update ${res.latest_version} is available from ${res.base_url}!`);
      } else {
        setNoticeMsg(`Bluetooth Studio ${res.current_version} is up to date.`);
      }
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleApplyUpdate = async () => {
    try {
      const res = await api.applyUpdate();
      setNoticeMsg(`Installed ${res.latest_version}! Restart Bluetooth Studio to run the new version.`);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  if (!state) {
    return (
      <div className="min-h-screen flex items-center justify-center text-slate-400 text-sm">
        Connecting to Bluetooth Studio engine...
      </div>
    );
  }

  const latestAgentActivity = state.recent_activity.find((a) => a.actor !== "user");

  return (
    <div className="min-h-screen flex flex-col">
      {/* Top Bar */}
      <header className="sticky top-0 z-20 border-b border-slate-800 bg-slate-950/90 backdrop-blur px-5 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="w-9 h-9 rounded-lg bg-sky-500/15 border border-sky-500/40 flex items-center justify-center text-sky-400">
            <Bluetooth className="w-5 h-5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-base font-bold tracking-tight text-slate-100">Bluetooth Studio</h1>
              <span className="text-[11px] font-mono px-2 py-0.5 rounded bg-slate-800 text-sky-300 border border-slate-700">
                {state.adapter.os.toUpperCase()} · v{state.version}
              </span>
            </div>
            <p className="text-[11px] text-slate-400 font-mono">
              Adapter: {state.adapter.presented_name || "No Radio"} ({state.adapter.address || "—"}) ·{" "}
              <span className={state.adapter.power_state === "on" ? "text-emerald-400" : "text-amber-400"}>
                {state.adapter.power_state}
              </span>
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={handleToggleLock}
            className={`px-3 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 border ${
              state.agent_locked
                ? "bg-amber-500/20 border-amber-500/50 text-amber-300"
                : "bg-slate-900 border-slate-700 text-slate-200 hover:bg-slate-800"
            }`}
            title="Lock or unlock AI agent CLI/API commands coming from IronHost"
          >
            {state.agent_locked ? <Lock className="w-3.5 h-3.5" /> : <Unlock className="w-3.5 h-3.5" />}
            {state.agent_locked ? "Agent Locked" : "Agent Control Open"}
          </button>

          {updateInfo?.update_available ? (
            <button
              onClick={handleApplyUpdate}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-emerald-500 hover:bg-emerald-400 text-slate-950 inline-flex items-center gap-1.5"
            >
              <DownloadCloud className="w-3.5 h-3.5" /> Install v{updateInfo.latest_version}
            </button>
          ) : (
            <button
              disabled={checkingUpdate}
              onClick={handleCheckUpdate}
              className="px-3 py-1.5 rounded-lg text-xs font-medium bg-slate-900 hover:bg-slate-800 border border-slate-700 text-slate-300 inline-flex items-center gap-1.5"
            >
              <DownloadCloud className="w-3.5 h-3.5" />
              {checkingUpdate ? "Checking..." : "Iron Update"}
            </button>
          )}
        </div>
      </header>

      {/* Live IronHost Agent Visibility Banner */}
      {latestAgentActivity && (
        <div className="bg-sky-950/40 border-b border-sky-900/60 px-5 py-2 flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex items-center gap-2">
            <Bot className="w-4 h-4 text-sky-400 shrink-0" />
            <span className="font-semibold text-sky-300">{latestAgentActivity.actor}</span>
            <span className="font-mono text-slate-300">{latestAgentActivity.action}</span>
            {latestAgentActivity.intent && (
              <span className="text-slate-300">— &ldquo;{latestAgentActivity.intent}&rdquo;</span>
            )}
          </div>
          <span className="font-mono text-[11px] text-slate-400">{latestAgentActivity.summary}</span>
        </div>
      )}

      {/* Alerts */}
      {(errorMsg || noticeMsg) && (
        <div className="px-5 pt-3 space-y-2">
          {errorMsg && (
            <div className="rounded-lg bg-rose-950/60 border border-rose-700/60 px-3.5 py-2 text-xs text-rose-200 flex items-center justify-between">
              <span className="flex items-center gap-2">
                <AlertCircle className="w-4 h-4 shrink-0" /> {errorMsg}
              </span>
              <button onClick={() => setErrorMsg(null)} className="text-rose-300 hover:underline">
                Dismiss
              </button>
            </div>
          )}
          {noticeMsg && (
            <div className="rounded-lg bg-emerald-950/50 border border-emerald-700/50 px-3.5 py-2 text-xs text-emerald-200 flex items-center justify-between">
              <span className="flex items-center gap-2">
                <CheckCircle2 className="w-4 h-4 shrink-0" /> {noticeMsg}
              </span>
              <button onClick={() => setNoticeMsg(null)} className="text-emerald-300 hover:underline">
                Dismiss
              </button>
            </div>
          )}
        </div>
      )}

      {/* Navigation Tabs */}
      <nav className="px-5 pt-4 flex flex-wrap gap-2 border-b border-slate-800 pb-3">
        {[
          { id: "lab" as Tab, label: "Transfer Lab", icon: FlaskConical },
          { id: "pairing" as Tab, label: `Pairing & Devices (${state.paired_devices.length})`, icon: Link2 },
          { id: "history" as Tab, label: `Experiments (${state.experiments.length})`, icon: History },
          { id: "limits" as Tab, label: "Nokia Limits & Capabilities", icon: BookOpen },
          { id: "agent" as Tab, label: "IronHost Agent Feed", icon: Activity },
        ].map((t) => {
          const Icon = t.icon;
          const active = tab === t.id;
          return (
            <button
              key={t.id}
              onClick={() => setTab(t.id)}
              className={`px-3.5 py-1.5 rounded-lg text-xs font-semibold inline-flex items-center gap-2 border transition ${
                active
                  ? "bg-sky-500/20 border-sky-500 text-sky-300"
                  : "bg-slate-900/60 border-slate-800 text-slate-400 hover:text-slate-200"
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              {t.label}
            </button>
          );
        })}
      </nav>

      {/* Main Content */}
      <main className="flex-1 p-5 max-w-[1600px] w-full mx-auto">
        {tab === "lab" && (
          <TransferLab
            config={state.config}
            defaults={state.btserver_defaults}
            devices={[...state.paired_devices, ...state.discovered_devices].filter(
              (d, idx, arr) => arr.findIndex((x) => x.address === d.address) === idx
            )}
            targetMAC={targetMAC}
            onSelectTarget={setTargetMAC}
            onConfigChange={handleConfigChange}
            activeTransfer={state.active_transfer}
            livePackets={livePackets}
            lastExperiment={state.experiments[0] ?? null}
            receiverRunning={state.receiver_running}
            inboundFiles={state.inbound_files}
            onError={setErrorMsg}
          />
        )}
        {tab === "pairing" && (
          <PairingPanel
            adapter={state.adapter}
            paired={state.paired_devices}
            discovered={state.discovered_devices}
            autoPair={state.auto_pair}
            onSelectForTransfer={(mac) => {
              setTargetMAC(mac);
              setTab("lab");
            }}
            onRefresh={loadState}
            onError={setErrorMsg}
            onNotice={setNoticeMsg}
          />
        )}
        {tab === "history" && (
          <ExperimentHistoryView
            experiments={state.experiments}
            onReplayConfig={(cfg, mac) => {
              handleConfigChange(cfg);
              setTargetMAC(mac);
              setTab("lab");
            }}
          />
        )}
        {tab === "limits" && <KnowledgeBaseView items={state.knowledge_base} />}
        {tab === "agent" && (
          <AgentActivityView activity={state.recent_activity} onNotice={setNoticeMsg} />
        )}
      </main>
    </div>
  );
}
