import type {
  AdapterInfo,
  AutoFindResult,
  DeviceInfo,
  ExperimentRecord,
  RadarStatus,
  SendConfig,
  StateSnapshot,
  StudioPrefs,
  SweepReport,
  UpdateCheckResult,
} from "./types";

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      "X-BTStudio-Actor": "user",
      "X-BTStudio-Source": "ui",
      ...(init?.headers ?? {}),
    },
  });
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) {
    const msg =
      typeof data === "object" && data && "error" in data
        ? String((data as { error: unknown }).error)
        : `HTTP ${res.status}: ${text}`;
    throw new Error(msg);
  }
  return data as T;
}

export const api = {
  status: () => req<StateSnapshot>("/api/status"),
  updateConfig: (cfg: SendConfig) =>
    req<SendConfig>("/api/config", { method: "PUT", body: JSON.stringify(cfg) }),
  resetDefaults: () =>
    req<SendConfig>("/api/config/reset", { method: "POST" }),
  updatePrefs: (prefs: StudioPrefs) =>
    req<StudioPrefs>("/api/prefs", { method: "PUT", body: JSON.stringify(prefs) }),
  wakeRadio: () =>
    req<{ woke: boolean; message: string; adapter: AdapterInfo }>("/api/radio/wake", {
      method: "POST",
    }),
  startRadar: (interval_sec = 12) =>
    req<RadarStatus>("/api/radar/start", {
      method: "POST",
      body: JSON.stringify({ interval_sec }),
    }),
  stopRadar: () => req<RadarStatus>("/api/radar/stop", { method: "POST" }),
  autoFindPhone: () => req<AutoFindResult>("/api/radar/auto-find", { method: "POST" }),
  runSweep: (
    target_mac: string,
    suite:
      | "filename_escalate"
      | "charset_probe"
      | "speed_tuner"
      | "size_escalate"
      | "srm_probe"
      | "crash_hunter"
      | "chunk_matrix"
      | "filename_ladder"
      | "quirks_probe"
  ) =>
    req<SweepReport>("/api/sweep/run", {
      method: "POST",
      body: JSON.stringify({ target_mac, suite }),
    }),
  setAgentLock: (locked: boolean) =>
    req<{ agent_locked: boolean }>("/api/agent-lock", {
      method: "POST",
      body: JSON.stringify({ locked }),
    }),
  setAdapterName: (name: string) =>
    req<AdapterInfo>("/api/adapter/name", {
      method: "POST",
      body: JSON.stringify({ name }),
    }),
  setRadioMode: (connectable: boolean, discoverable: boolean) =>
    req<AdapterInfo>("/api/adapter/mode", {
      method: "POST",
      body: JSON.stringify({ connectable, discoverable }),
    }),
  recoverRadio: () =>
    req<{ message: string }>("/api/adapter/recover", { method: "POST" }),
  scanDevices: (duration_sec = 8) =>
    req<DeviceInfo[]>("/api/devices/scan", {
      method: "POST",
      body: JSON.stringify({ duration_sec }),
    }),
  pairDevice: (opts: {
    address: string;
    pin: string;
    require_mitm: boolean;
    auto_accept: boolean;
    trust: boolean;
    timeout_sec?: number;
  }) =>
    req<{ success: boolean; message: string; method: string; presented_name: string }>(
      "/api/devices/pair",
      { method: "POST", body: JSON.stringify(opts) }
    ),
  unpairDevice: (address: string) =>
    req<{ ok: boolean }>("/api/devices/unpair", {
      method: "POST",
      body: JSON.stringify({ address }),
    }),
  probeOPP: (mac: string) =>
    req<{ mac: string; opp_channel: number; supports_opp: boolean }>(
      `/api/devices/probe-opp?mac=${encodeURIComponent(mac)}`
    ),
  inspectLinkKey: (mac: string) =>
    req<{ address: string; available: boolean; source: string; key_hex?: string; note?: string }>(
      `/api/devices/link-key?mac=${encodeURIComponent(mac)}`
    ),
  startAutoPair: (code: string, pin: string, minutes: number) =>
    req("/api/autopair/start", {
      method: "POST",
      body: JSON.stringify({ code, pin, minutes }),
    }),
  stopAutoPair: () => req("/api/autopair/stop", { method: "POST" }),
  sendFile: (payload: Record<string, unknown>) =>
    req<ExperimentRecord>("/api/transfer/send", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  abortTransfer: () => req<{ aborted: boolean }>("/api/transfer/abort", { method: "POST" }),
  startReceiver: () => req<{ running: boolean }>("/api/receiver/start", { method: "POST" }),
  stopReceiver: () => req<{ running: boolean }>("/api/receiver/stop", { method: "POST" }),
  saveSendConfig: (cfg: Record<string, unknown>) =>
    req<import("./types").SavedSendConfig>("/api/saved-configs", {
      method: "POST",
      body: JSON.stringify(cfg),
    }),
  deleteSendConfig: (id: string) =>
    req<{ deleted: boolean }>("/api/saved-configs/delete", {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  runSavedConfig: (id: string, target_mac?: string) =>
    req<ExperimentRecord>("/api/saved-configs/run", {
      method: "POST",
      body: JSON.stringify({ id, target_mac }),
    }),
  saveSchedule: (job: Record<string, unknown>) =>
    req<import("./types").ScheduleJob>("/api/schedules", {
      method: "POST",
      body: JSON.stringify(job),
    }),
  deleteSchedule: (id: string) =>
    req<{ deleted: boolean }>("/api/schedules/delete", {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  startSchedule: (id: string) =>
    req<import("./types").ScheduleJob>("/api/schedules/start", {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  stopSchedule: (id: string) =>
    req<import("./types").ScheduleJob>("/api/schedules/stop", {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  runScheduleNow: (id: string) =>
    req<import("./types").ScheduleJob>("/api/schedules/run", {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  checkUpdate: () => req<UpdateCheckResult>("/api/update/check"),
  applyUpdate: () => req<UpdateCheckResult>("/api/update/apply", { method: "POST" }),
  agentGuide: async () => {
    const res = await fetch("/api/agent-guide");
    return res.text();
  },
};
