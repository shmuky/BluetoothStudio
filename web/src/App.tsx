import React, { useEffect, useState } from "react";
import {
  Bluetooth,
  Lock,
  Unlock,
  DownloadCloud,
  Activity,
  FlaskConical,
  Radar,
  Gauge,
  History,
  BookOpen,
  Bot,
  AlertCircle,
  CheckCircle2,
  Power,
  Sun,
  Moon,
  Languages,
  PanelLeftClose,
  PanelLeftOpen,
  Smartphone,
  Bookmark,
} from "lucide-react";
import { api } from "./api";
import { TransferLab } from "./components/TransferLab";
import { PairingPanel } from "./components/PairingPanel";
import { LimitFinderView } from "./components/LimitFinderView";
import { SavedAndSchedulerView } from "./components/SavedAndSchedulerView";
import {
  AgentActivityView,
  ExperimentHistoryView,
  KnowledgeBaseView,
} from "./components/HistoryAndLimits";
import type {
  ActivityEntry,
  ExperimentRecord,
  PacketTrace,
  SavedSendConfig,
  SendConfig,
  StateSnapshot,
  SweepReport,
  UpdateCheckResult,
} from "./types";

type Tab = "lab" | "saved" | "pairing" | "sweeps" | "history" | "limits" | "agent";

export default function App() {
  const [state, setState] = useState<StateSnapshot | null>(null);
  const [tab, setTab] = useState<Tab>("lab");
  const [targetMAC, setTargetMAC] = useState("");
  const [livePackets, setLivePackets] = useState<PacketTrace[]>([]);
  const [activeSweep, setActiveSweep] = useState<SweepReport | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [noticeMsg, setNoticeMsg] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateCheckResult | null>(null);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [waking, setWaking] = useState(false);
  const [railCollapsed, setRailCollapsed] = useState(false);
  const [lightTheme, setLightTheme] = useState(false);
  const [he, setHe] = useState(false);

  useEffect(() => {
    document.documentElement.classList.toggle("light", lightTheme);
  }, [lightTheme]);

  useEffect(() => {
    document.documentElement.dir = he ? "rtl" : "ltr";
    document.documentElement.lang = he ? "he" : "en";
  }, [he]);

  const loadState = async () => {
    try {
      const raw = await api.status();
      const snap: StateSnapshot = {
        ...raw,
        paired_devices: raw.paired_devices ?? [],
        discovered_devices: raw.discovered_devices ?? [],
        recent_activity: raw.recent_activity ?? [],
        experiments: raw.experiments ?? [],
        sweeps: raw.sweeps ?? [],
        profiles: raw.profiles ?? [],
        saved_configs: raw.saved_configs ?? [],
        schedules: raw.schedules ?? [],
        inbound_files: raw.inbound_files ?? [],
        knowledge_base: raw.knowledge_base ?? [],
        prefs: raw.prefs ?? { auto_wake_bluetooth: true, radio_watchdog: false, radar_interval_sec: 12 },
        radar: raw.radar ?? { running: false, interval_sec: 12, found_count: 0, dumb_phones: 0 },
      };
      setState(snap);
      if (!targetMAC && snap.paired_devices.length > 0) {
        const preferred =
          snap.paired_devices.find((d) => d.is_likely_dumb_phone) || snap.paired_devices[0];
        setTargetMAC(preferred.address);
      }
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  useEffect(() => {
    loadState();

    const es = new EventSource("/api/events");
    es.addEventListener("config", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, config: ev.payload } : prev));
    });
    es.addEventListener("saved_configs", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, saved_configs: ev.payload ?? [] } : prev));
    });
    es.addEventListener("schedules", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, schedules: ev.payload ?? [] } : prev));
    });
    es.addEventListener("prefs", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, prefs: ev.payload } : prev));
    });
    es.addEventListener("radar", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, radar: ev.payload } : prev));
    });
    es.addEventListener("adapter", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, adapter: ev.payload } : prev));
    });
    es.addEventListener("paired", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, paired_devices: ev.payload ?? [] } : prev));
    });
    es.addEventListener("discovered", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, discovered_devices: ev.payload ?? [] } : prev));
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
    es.addEventListener("sweep_progress", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setActiveSweep(ev.payload as SweepReport);
    });
    es.addEventListener("sweep_done", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      const rep = ev.payload as SweepReport;
      setActiveSweep(null);
      setState((prev) => (prev ? { ...prev, sweeps: [rep, ...prev.sweeps] } : prev));
    });
    es.addEventListener("profiles", (e) => {
      const ev = JSON.parse((e as MessageEvent).data);
      setState((prev) => (prev ? { ...prev, profiles: ev.payload ?? [] } : prev));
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
      /* ignore transient debounce */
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

  const handleWakeRadio = async () => {
    setWaking(true);
    try {
      const res = await api.wakeRadio();
      setNoticeMsg(res.message || "Bluetooth radio is ON.");
      await loadState();
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    } finally {
      setWaking(false);
    }
  };

  const handleCheckUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const res = await api.checkUpdate();
      setUpdateInfo(res);
      if (res.error) setNoticeMsg(`Update check: ${res.error}`);
      else if (res.update_available) setNoticeMsg(`v${res.latest_version} is available from Iron Releases!`);
      else setNoticeMsg(`Bluetooth Studio v${res.current_version} is up to date.`);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleApplyUpdate = async () => {
    try {
      const res = await api.applyUpdate();
      setNoticeMsg(`Installed v${res.latest_version}! Restart Bluetooth Studio to apply.`);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  if (!state) {
    return (
      <div className="min-h-screen flex items-center justify-center text-[var(--text-3)] text-sm">
        Connecting to Bluetooth Studio engine...
      </div>
    );
  }

  const allDevices = [...state.paired_devices, ...state.discovered_devices].filter(
    (d, idx, arr) => arr.findIndex((x) => x.address === d.address) === idx
  );
  const selectedDevice = allDevices.find((d) => d.address === targetMAC);
  const latestAgentActivity = state.recent_activity.find((a) => a.actor !== "user");
  const radioOn = state.adapter.power_state === "on";

  const anyScheduleRunning = state.schedules.some((j) => j.running);

  const navItems: Array<{ id: Tab; label: string; icon: React.ComponentType<{ className?: string }>; badge?: string | number; pulse?: boolean }> = [
    { id: "lab", label: he ? "מעבדת העברה" : "Transfer Lab", icon: FlaskConical, pulse: state.active_transfer.active },
    { id: "saved", label: he ? "תבניות ותזמון" : "Saved & Scheduler", icon: Bookmark, badge: state.saved_configs.length || undefined, pulse: anyScheduleRunning },
    { id: "pairing", label: he ? "רדאר וצימוד" : "Radar & Pairing", icon: Radar, badge: allDevices.length || undefined, pulse: state.radar.running },
    { id: "sweeps", label: he ? "מאתר גבולות" : "Limit-Finder", icon: Gauge, badge: state.profiles.length || undefined },
    { id: "history", label: he ? "היסטוריית ניסויים" : "Experiments", icon: History, badge: state.experiments.length || undefined },
    { id: "limits", label: he ? "גבולות נוקיה" : "Nokia Reference", icon: BookOpen },
    { id: "agent", label: he ? "סוכני IronHost" : "IronHost Agents", icon: Activity, badge: state.recent_activity.length || undefined },
  ];

  return (
    <div className="min-h-screen flex bg-[var(--bg)] text-[var(--text)]">
      {/* Left Navigation Rail */}
      <aside
        className={`sticky top-0 h-screen shrink-0 border-e border-[var(--border)] bg-[var(--surface)] flex flex-col justify-between transition-all ${
          railCollapsed ? "w-[64px]" : "w-[228px]"
        }`}
      >
        <div className="p-3 space-y-4">
          {/* Brand */}
          <div className="flex items-center justify-between gap-2 px-1">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="w-8 h-8 rounded-xl bg-[var(--accent-soft)] border border-[var(--accent)]/40 flex items-center justify-center text-[var(--accent)] shrink-0">
                <Bluetooth className="w-4 h-4" />
              </div>
              {!railCollapsed && (
                <div className="min-w-0">
                  <div className="text-sm font-bold tracking-tight truncate">Bluetooth Studio</div>
                  <div className="text-[10px] font-mono text-[var(--text-4)]">
                    {state.adapter.os.toUpperCase()} · v{state.version}
                  </div>
                </div>
              )}
            </div>
            <button
              onClick={() => setRailCollapsed(!railCollapsed)}
              className="p-1 rounded-md text-[var(--text-4)] hover:text-[var(--text)] cursor-pointer"
              title="Toggle sidebar"
            >
              {railCollapsed ? <PanelLeftOpen className="w-4 h-4" /> : <PanelLeftClose className="w-4 h-4" />}
            </button>
          </div>

          {/* Nav Links */}
          <nav className="space-y-1">
            {navItems.map((item) => {
              const Icon = item.icon;
              const active = tab === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => setTab(item.id)}
                  title={item.label}
                  className={`w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-xl text-xs font-medium transition cursor-pointer ${
                    active
                      ? "bg-[var(--accent-soft)] text-[var(--accent)] font-semibold"
                      : "text-[var(--text-3)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                  }`}
                >
                  <span className="flex items-center gap-2.5 min-w-0">
                    <Icon className="w-4 h-4 shrink-0" />
                    {!railCollapsed && <span className="truncate">{item.label}</span>}
                  </span>
                  {!railCollapsed && (
                    <span className="flex items-center gap-1.5">
                      {item.pulse && <span className="w-2 h-2 rounded-full bg-[var(--ok)] animate-pulse" />}
                      {item.badge !== undefined && (
                        <span className="text-[10px] font-mono px-1.5 py-0.5 rounded-md bg-[var(--bg)] text-[var(--text-3)]">
                          {item.badge}
                        </span>
                      )}
                    </span>
                  )}
                </button>
              );
            })}
          </nav>
        </div>

        {/* Bottom Utility Controls */}
        <div className="p-3 border-t border-[var(--border)] space-y-2">
          <div className="flex items-center justify-center gap-1.5">
            <button
              onClick={() => setLightTheme(!lightTheme)}
              className="flex-1 py-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] inline-flex items-center justify-center gap-1 text-[11px] cursor-pointer"
              title="Toggle Light / Dark theme"
            >
              {lightTheme ? <Moon className="w-3.5 h-3.5" /> : <Sun className="w-3.5 h-3.5" />}
              {!railCollapsed && (lightTheme ? "Dark" : "Light")}
            </button>
            <button
              onClick={() => setHe(!he)}
              className="flex-1 py-1.5 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] text-[var(--text-2)] inline-flex items-center justify-center gap-1 text-[11px] cursor-pointer"
              title="Switch English / Hebrew (RTL)"
            >
              <Languages className="w-3.5 h-3.5" />
              {!railCollapsed && (he ? "EN" : "עב")}
            </button>
          </div>
        </div>
      </aside>

      {/* Right Main Area */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Sleek Command Top Bar */}
        <header className="sticky top-0 z-20 border-b border-[var(--border)] bg-[var(--surface)]/90 backdrop-blur px-5 py-2.5 flex flex-wrap items-center justify-between gap-2.5">
          {/* Active Target Phone & Radio Power Pill */}
          <div className="flex flex-wrap items-center gap-2">
            {radioOn ? (
              <span className="inline-flex items-center gap-2 px-3 py-1.5 rounded-xl bg-[var(--ok-soft)] text-[var(--ok)] text-xs font-medium">
                <span className="w-2 h-2 rounded-full bg-[var(--ok)]" />
                <span className="font-mono">{state.adapter.presented_name || "BT ON"}</span>
                {state.adapter.address && (
                  <span className="text-[10px] font-mono opacity-75 hidden sm:inline">({state.adapter.address})</span>
                )}
              </span>
            ) : (
              <button
                disabled={waking}
                onClick={handleWakeRadio}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[var(--warn-soft)] border border-[var(--warn)]/40 text-[var(--warn)] text-xs font-bold cursor-pointer hover:opacity-90"
              >
                <Power className={`w-3.5 h-3.5 ${waking ? "animate-spin" : ""}`} />
                {waking
                  ? he ? "מעיר בלוטות׳..." : "Waking Bluetooth..."
                  : he
                  ? `בלוטות׳ כבוי (${state.adapter.hardware_name || "מתאם"}) — לחץ להפעלה`
                  : `Bluetooth OFF${state.adapter.hardware_name ? ` (${state.adapter.hardware_name})` : ""} — Click to Wake`}
              </button>
            )}

            <button
              onClick={() => setTab("pairing")}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] text-xs text-[var(--text-2)] hover:border-[var(--accent)] cursor-pointer"
            >
              <Smartphone className="w-3.5 h-3.5 text-[var(--accent)]" />
              {selectedDevice ? (
                <span className="font-medium">
                  {selectedDevice.name} <span className="font-mono text-[10px] text-[var(--text-4)]">({selectedDevice.address})</span>
                </span>
              ) : targetMAC ? (
                <span className="font-mono">{targetMAC}</span>
              ) : (
                <span className="text-[var(--text-4)]">{he ? "לא נבחר טלפון" : "No target phone"}</span>
              )}
            </button>
          </div>

          {/* Right: Agent Lock & Iron Auto-Update */}
          <div className="flex items-center gap-2">
            <button
              onClick={handleToggleLock}
              className={`px-3 py-1.5 rounded-xl text-xs font-semibold inline-flex items-center gap-1.5 border cursor-pointer ${
                state.agent_locked
                  ? "bg-[var(--warn-soft)] border-[var(--warn)]/40 text-[var(--warn)]"
                  : "bg-[var(--surface-2)] border-[var(--border)] text-[var(--text-2)] hover:bg-[var(--surface-3)]"
              }`}
            >
              {state.agent_locked ? <Lock className="w-3.5 h-3.5" /> : <Unlock className="w-3.5 h-3.5" />}
              {state.agent_locked ? (he ? "סוכן נעול" : "Agent Locked") : he ? "סוכן פתוח" : "Agent Open"}
            </button>

            {updateInfo?.update_available ? (
              <button
                onClick={handleApplyUpdate}
                className="px-3 py-1.5 rounded-xl text-xs font-bold bg-[var(--ok)] text-slate-950 inline-flex items-center gap-1.5 cursor-pointer"
              >
                <DownloadCloud className="w-3.5 h-3.5" /> Install v{updateInfo.latest_version}
              </button>
            ) : (
              <button
                disabled={checkingUpdate}
                onClick={handleCheckUpdate}
                className="px-3 py-1.5 rounded-xl text-xs font-medium bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer"
              >
                <DownloadCloud className="w-3.5 h-3.5" />
                {checkingUpdate ? "..." : he ? "עדכוני Iron" : "Iron Update"}
              </button>
            )}
          </div>
        </header>

        {/* Live IronHost Agent Activity Strip */}
        {latestAgentActivity && (
          <div className="bg-[var(--accent-soft)] border-b border-[var(--accent)]/20 px-5 py-1.5 flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex items-center gap-2">
              <Bot className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" />
              <span className="font-semibold text-[var(--accent)]">{latestAgentActivity.actor}</span>
              <span className="font-mono text-[var(--text)]">{latestAgentActivity.action}</span>
              {latestAgentActivity.intent && (
                <span className="text-[var(--text-2)]">— &ldquo;{latestAgentActivity.intent}&rdquo;</span>
              )}
            </div>
            <span className="font-mono text-[11px] text-[var(--text-3)]">{latestAgentActivity.summary}</span>
          </div>
        )}

        {/* Toast Alerts */}
        {(errorMsg || noticeMsg) && (
          <div className="px-5 pt-3 space-y-2">
            {errorMsg && (
              <div className="rounded-xl bg-[var(--err-soft)] border border-[var(--err)]/40 px-3.5 py-2 text-xs text-[var(--err)] flex items-center justify-between">
                <span className="flex items-center gap-2">
                  <AlertCircle className="w-4 h-4 shrink-0" /> {errorMsg}
                </span>
                <button onClick={() => setErrorMsg(null)} className="hover:underline cursor-pointer">
                  Dismiss
                </button>
              </div>
            )}
            {noticeMsg && (
              <div className="rounded-xl bg-[var(--ok-soft)] border border-[var(--ok)]/40 px-3.5 py-2 text-xs text-[var(--ok)] flex items-center justify-between">
                <span className="flex items-center gap-2">
                  <CheckCircle2 className="w-4 h-4 shrink-0" /> {noticeMsg}
                </span>
                <button onClick={() => setNoticeMsg(null)} className="hover:underline cursor-pointer">
                  Dismiss
                </button>
              </div>
            )}
          </div>
        )}

        {/* Main Workspace */}
        <main className="flex-1 p-5 max-w-[1600px] w-full mx-auto">
          {tab === "lab" && (
            <TransferLab
              he={he}
              config={state.config}
              defaults={state.btserver_defaults}
              devices={allDevices}
              targetMAC={targetMAC}
              onSelectTarget={setTargetMAC}
              onConfigChange={handleConfigChange}
              activeTransfer={state.active_transfer}
              livePackets={livePackets}
              lastExperiment={state.experiments[0] ?? null}
              receiverRunning={state.receiver_running}
              inboundFiles={state.inbound_files}
              onError={setErrorMsg}
              onNotice={setNoticeMsg}
            />
          )}
          {tab === "saved" && (
            <SavedAndSchedulerView
              he={he}
              devices={allDevices}
              targetMAC={targetMAC}
              btServerDefaults={state.btserver_defaults}
              savedConfigs={state.saved_configs}
              schedules={state.schedules}
              onLoadIntoLab={(sc: SavedSendConfig) => {
                handleConfigChange(sc.config);
                if (sc.target_mac) setTargetMAC(sc.target_mac);
                setTab("lab");
                setNoticeMsg(`Loaded "${sc.name}" into Transfer Lab`);
              }}
              onError={setErrorMsg}
              onNotice={setNoticeMsg}
            />
          )}
          {tab === "pairing" && (
            <PairingPanel
              he={he}
              adapter={state.adapter}
              prefs={state.prefs}
              radar={state.radar}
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
          {tab === "sweeps" && (
            <LimitFinderView
              he={he}
              targetMAC={targetMAC}
              sweeps={state.sweeps}
              activeSweep={activeSweep}
              profiles={state.profiles}
              onSelectTarget={(mac) => {
                setTargetMAC(mac);
                setTab("lab");
              }}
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
    </div>
  );
}
