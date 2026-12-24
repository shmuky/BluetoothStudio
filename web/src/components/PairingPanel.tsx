import React, { useState } from "react";
import {
  BluetoothSearching,
  KeyRound,
  Link2,
  RefreshCw,
  Trash2,
  Power,
  Edit3,
  Radio,
  Radar,
  Sparkles,
  Smartphone,
  Shield,
} from "lucide-react";
import { api } from "../api";
import type { AdapterInfo, AutoPairStatus, DeviceInfo, RadarStatus, StudioPrefs } from "../types";

interface Props {
  he: boolean;
  adapter: AdapterInfo;
  prefs: StudioPrefs;
  radar: RadarStatus;
  paired: DeviceInfo[];
  discovered: DeviceInfo[];
  autoPair: AutoPairStatus;
  onSelectForTransfer: (mac: string) => void;
  onRefresh: () => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}

export const PairingPanel: React.FC<Props> = ({
  he,
  adapter,
  prefs,
  radar,
  paired,
  discovered,
  autoPair,
  onSelectForTransfer,
  onRefresh,
  onError,
  onNotice,
}) => {
  const [newName, setNewName] = useState(adapter.presented_name || "");
  const [scanning, setScanning] = useState(false);
  const [autoFinding, setAutoFinding] = useState(false);
  const [waking, setWaking] = useState(false);
  const [pairMAC, setPairMAC] = useState("");
  const [pairPIN, setPairPIN] = useState("0000");
  const [requireMITM, setRequireMITM] = useState(false);
  const [autoAccept, setAutoAccept] = useState(true);
  const [trust, setTrust] = useState(true);
  const [pairing, setPairing] = useState(false);
  const [autoCode, setAutoCode] = useState("");

  const handleWake = async () => {
    setWaking(true);
    try {
      const res = await api.wakeRadio();
      onNotice(res.message || "Bluetooth radio is awake.");
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setWaking(false);
    }
  };

  const handleAutoFind = async () => {
    setAutoFinding(true);
    try {
      const res = await api.autoFindPhone();
      if (res.recommended) {
        onSelectForTransfer(res.recommended.address);
        onNotice(
          `${res.woke_radio ? "Woke Bluetooth + " : ""}Auto-detected ${res.recommended.name || res.recommended.address} (${res.recommended.address})!`
        );
      } else {
        onNotice(`Auto-find scanned ${res.devices.length} device(s). Make sure your Nokia's Bluetooth visibility is ON.`);
      }
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setAutoFinding(false);
    }
  };

  const toggleRadar = async () => {
    try {
      if (radar.running) {
        await api.stopRadar();
        onNotice("Stopped live Classic radar.");
      } else {
        await api.startRadar(prefs.radar_interval_sec || 12);
        onNotice("Started continuous Bluetooth Classic radar (auto-pauses during transfers).");
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const togglePref = async (patch: Partial<StudioPrefs>) => {
    try {
      await api.updatePrefs({ ...prefs, ...patch });
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleRename = async () => {
    try {
      const updated = await api.setAdapterName(newName);
      onNotice(`Presented adapter name updated to "${updated.presented_name}"`);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleMode = async (connectable: boolean, discoverable: boolean) => {
    try {
      await api.setRadioMode(connectable, discoverable);
      onNotice(`Radio mode: connectable=${connectable}, discoverable=${discoverable}`);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleScan = async () => {
    setScanning(true);
    try {
      const found = await api.scanDevices(8);
      onNotice(`Classic BR/EDR scan found ${found.length} device(s).`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setScanning(false);
    }
  };

  const handlePair = async (macOverride?: string) => {
    const mac = (macOverride ?? pairMAC).trim();
    if (!mac) return onError("Enter a MAC address to pair.");
    setPairing(true);
    try {
      const res = await api.pairDevice({
        address: mac,
        pin: pairPIN,
        require_mitm: requireMITM,
        auto_accept: autoAccept,
        trust,
      });
      onNotice(res.message);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    } finally {
      setPairing(false);
    }
  };

  const handleUnpair = async (mac: string) => {
    try {
      await api.unpairDevice(mac);
      onNotice(`Unpaired ${mac}`);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleProbeOPP = async (mac: string) => {
    try {
      const res = await api.probeOPP(mac);
      onNotice(
        `${mac} supports OBEX Object Push (0x1105)` +
          (res.opp_channel > 0 ? ` on RFCOMM channel ${res.opp_channel}` : " (auto SDP resolution)")
      );
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleLinkKey = async (mac: string) => {
    try {
      const res = await api.inspectLinkKey(mac);
      onNotice(res.available ? `Link Key (${mac}): ${res.key_hex}` : `${mac}: ${res.note}`);
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleAutoPairToggle = async () => {
    try {
      if (autoPair.active) {
        await api.stopAutoPair();
        onNotice("Stopped 6-digit auto-pair watcher.");
      } else {
        const code = autoCode.trim() || String(Math.floor(100000 + Math.random() * 900000));
        setAutoCode(code);
        await api.startAutoPair(code, pairPIN, 10);
        onNotice(`Watching every 5s for phone renamed to "${code}".`);
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  // Merge paired + discovered into unified list sorted with likely dumb phones first
  const allDevices = [...paired, ...discovered]
    .reduce<DeviceInfo[]>((acc, d) => {
      const idx = acc.findIndex((x) => x.address === d.address);
      if (idx === -1) acc.push(d);
      else acc[idx] = { ...acc[idx], ...d, paired: acc[idx].paired || d.paired };
      return acc;
    }, [])
    .sort((a, b) => Number(b.is_likely_dumb_phone) - Number(a.is_likely_dumb_phone));

  return (
    <div className="space-y-5">
      {/* Smart Auto-Detect & Radio Automation Hero Bar */}
      <section className="studio-card p-4 flex flex-wrap items-center justify-between gap-4 border-[var(--accent)]/30">
        <div className="space-y-1">
          <h2 className="text-sm font-bold text-[var(--text)] flex items-center gap-2">
            <Radar className="w-4 h-4 text-[var(--accent)]" />
            {he ? "זיהוי אוטומטי ורדאר בלוטות׳ קלאסי" : "Smart Auto-Detect & Live Classic Radar"}
          </h2>
          <p className="text-xs text-[var(--text-3)]">
            {he
              ? "מעיר את מתאם הבלוטות׳ אוטומטית גם כשהוא כבוי, סורק מכשירי BR/EDR, בודק תמיכת OBEX OPP ומסמן טלפוני נוקיה."
              : "Automatically wakes Bluetooth even when turned OFF, scans BR/EDR devices, probes OBEX OPP (0x1105), and highlights Nokia dumb phones."}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            disabled={autoFinding}
            onClick={handleAutoFind}
            className="px-4 py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-50 text-slate-950 text-xs font-bold inline-flex items-center gap-1.5 cursor-pointer"
          >
            <Sparkles className={`w-3.5 h-3.5 ${autoFinding ? "animate-spin" : ""}`} />
            {autoFinding ? (he ? "מחפש..." : "Auto-Finding...") : he ? "מצא נוקיה אוטומטית" : "Auto-Find My Phone"}
          </button>

          <button
            onClick={toggleRadar}
            className={`px-3.5 py-2 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 border cursor-pointer ${
              radar.running
                ? "bg-[var(--ok-soft)] border-[var(--ok)]/40 text-[var(--ok)]"
                : "bg-[var(--surface-2)] border-[var(--border)] text-[var(--text-2)] hover:bg-[var(--surface-3)]"
            }`}
          >
            <Radio className={`w-3.5 h-3.5 ${radar.running ? "animate-pulse" : ""}`} />
            {radar.running ? (he ? "רדאר חי פעיל (עצור)" : "Live Radar ON (Stop)") : he ? "הפעל רדאר רציף" : "Start Live Radar"}
          </button>

          <button
            disabled={scanning}
            onClick={handleScan}
            className="px-3.5 py-2 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] text-xs font-medium text-[var(--text-2)] inline-flex items-center gap-1.5 cursor-pointer"
          >
            <BluetoothSearching className={`w-3.5 h-3.5 ${scanning ? "animate-pulse" : ""}`} />
            {scanning ? (he ? "סורק..." : "Scanning...") : he ? "סריקה חד-פעמית" : "Scan Once"}
          </button>
        </div>

        <div className="w-full flex flex-wrap items-center gap-5 pt-2 border-t border-[var(--border)] text-xs text-[var(--text-2)]">
          <label className="inline-flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={prefs.auto_wake_bluetooth}
              onChange={(e) => togglePref({ auto_wake_bluetooth: e.target.checked })}
              className="accent-[var(--accent)]"
            />
            <Power className="w-3.5 h-3.5 text-[var(--accent)]" />
            {he ? "הער בלוטות׳ אוטומטית כשהוא כבוי" : "Auto-wake Bluetooth when OFF"}
          </label>
          <label className="inline-flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={prefs.radio_watchdog}
              onChange={(e) => togglePref({ radio_watchdog: e.target.checked })}
              className="accent-[var(--accent)]"
            />
            <Shield className="w-3.5 h-3.5 text-[var(--ok)]" />
            {he ? "שומר מתאם (Watchdog כל 5 שניות)" : "Background Radio Watchdog (5s)"}
          </label>
          {radar.message && <span className="text-[11px] font-mono text-[var(--text-4)] ms-auto">{radar.message}</span>}
        </div>
      </section>

      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        {/* Left: Adapter Identity & Pairing Lab */}
        <div className="xl:col-span-5 space-y-4">
          <section className="studio-card p-4 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                {he ? "מתאם מקומי ושם מחשב בצימוד" : "Local Adapter & Presented Name"}
              </h2>
              <button
                disabled={waking}
                onClick={handleWake}
                className={`text-xs px-2.5 py-1 rounded-lg border inline-flex items-center gap-1 cursor-pointer ${
                  adapter.power_state !== "on"
                    ? "bg-[var(--warn-soft)] border-[var(--warn)]/40 text-[var(--warn)] font-semibold"
                    : "bg-[var(--surface-2)] border-[var(--border)] text-[var(--text-2)]"
                }`}
              >
                <Power className="w-3 h-3" />
                {waking ? "Waking..." : adapter.power_state !== "on" ? "Wake Bluetooth" : "Reset Radio"}
              </button>
            </div>

            <div className="grid grid-cols-2 gap-2.5 text-xs bg-[var(--bg)] rounded-xl p-3 border border-[var(--border)] font-mono">
              <div>
                <span className="text-[10px] text-[var(--text-4)] block font-sans">Hardware</span>
                <span className="text-[var(--text)] truncate block">
                  {adapter.hardware_name || adapter.os.toUpperCase()}
                </span>
              </div>
              <div>
                <span className="text-[10px] text-[var(--text-4)] block font-sans">Local MAC</span>
                <span className="text-[var(--accent)]">{adapter.address || "—"}</span>
              </div>
              <div>
                <span className="text-[10px] text-[var(--text-4)] block font-sans">Presented Name</span>
                <span className="text-[var(--ok)]">{adapter.presented_name || "—"}</span>
              </div>
              <div>
                <span className="text-[10px] text-[var(--text-4)] block font-sans">State</span>
                <span className={adapter.power_state === "on" ? "text-[var(--ok)]" : "text-[var(--warn)]"}>
                  {adapter.power_state} {adapter.power_state === "off" && adapter.hardware_present ? "(hardware ready)" : ""}
                </span>
              </div>
            </div>

            <div className="space-y-1.5">
              <label className="text-[11px] text-[var(--text-3)] flex items-center gap-1.5">
                <Edit3 className="w-3 h-3" />
                {he ? "שם המחשב המוצג לטלפון בבקשת צימוד" : "Computer Name Presented During Pairing"}
              </label>
              <div className="flex gap-2">
                <input
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="e.g. NokiaTestPC"
                  className="studio-input flex-1 px-3 py-1.5 text-xs font-mono"
                />
                <button
                  onClick={handleRename}
                  className="px-3 py-1.5 rounded-lg bg-[var(--accent)] text-slate-950 text-xs font-semibold cursor-pointer"
                >
                  {adapter.can_rename_live ? "Apply Live" : "Info"}
                </button>
              </div>
              {adapter.rename_note && <p className="text-[11px] text-[var(--text-4)]">{adapter.rename_note}</p>}
            </div>

            <div className="flex gap-2">
              <button
                onClick={() => handleMode(true, false)}
                className={`flex-1 py-1.5 text-xs rounded-lg border cursor-pointer ${
                  adapter.connectable && !adapter.discoverable
                    ? "bg-[var(--accent-soft)] border-[var(--accent)] text-[var(--accent)]"
                    : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                }`}
              >
                Connectable Only
              </button>
              <button
                onClick={() => handleMode(true, true)}
                className={`flex-1 py-1.5 text-xs rounded-lg border cursor-pointer ${
                  adapter.discoverable
                    ? "bg-[var(--ok-soft)] border-[var(--ok)] text-[var(--ok)]"
                    : "bg-[var(--bg)] border-[var(--border)] text-[var(--text-3)]"
                }`}
              >
                Discoverable
              </button>
            </div>
          </section>

          <section className="studio-card p-4 space-y-3">
            <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
              {he ? "מעבדת צימוד (SSP / PIN + קוד 6 ספרות)" : "Pairing Lab (SSP / PIN & 6-Digit Auto-Pair)"}
            </h2>
            <div className="grid grid-cols-3 gap-2">
              <input
                value={pairMAC}
                onChange={(e) => setPairMAC(e.target.value)}
                placeholder="AA:BB:CC:DD:EE:FF"
                className="studio-input col-span-2 px-3 py-1.5 text-xs font-mono"
                dir="ltr"
              />
              <input
                value={pairPIN}
                onChange={(e) => setPairPIN(e.target.value)}
                placeholder="PIN 0000"
                className="studio-input px-3 py-1.5 text-xs font-mono"
                dir="ltr"
              />
            </div>

            <div className="flex flex-wrap gap-3.5 text-xs text-[var(--text-2)]">
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" checked={requireMITM} onChange={(e) => setRequireMITM(e.target.checked)} className="accent-[var(--accent)]" />
                MITM
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" checked={autoAccept} onChange={(e) => setAutoAccept(e.target.checked)} className="accent-[var(--accent)]" />
                Auto-Accept
              </label>
              <label className="inline-flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" checked={trust} onChange={(e) => setTrust(e.target.checked)} className="accent-[var(--accent)]" />
                Trust (BlueZ)
              </label>
            </div>

            <button
              disabled={pairing}
              onClick={() => handlePair()}
              className="w-full py-2 rounded-lg bg-[var(--accent)] hover:opacity-90 disabled:opacity-50 text-slate-950 text-xs font-bold inline-flex items-center justify-center gap-1.5 cursor-pointer"
            >
              <Link2 className="w-3.5 h-3.5" />
              {pairing ? "Pairing..." : "Pair Device"}
            </button>

            <div className="border-t border-[var(--border)] pt-3 space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-[var(--text-2)]">btserver 6-Digit Auto-Pair Watcher</span>
                {autoPair.active && <span className="font-mono text-[var(--ok)]">Active: {autoPair.code}</span>}
              </div>
              <div className="flex gap-2">
                <input
                  value={autoCode}
                  onChange={(e) => setAutoCode(e.target.value)}
                  placeholder="6-digit code (blank = random)"
                  className="studio-input flex-1 px-3 py-1.5 text-xs font-mono"
                />
                <button
                  onClick={handleAutoPairToggle}
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold cursor-pointer ${
                    autoPair.active
                      ? "bg-rose-600 text-white"
                      : "bg-[var(--surface-2)] border border-[var(--border)] text-[var(--text-2)]"
                  }`}
                >
                  {autoPair.active ? "Stop" : "Start Watch"}
                </button>
              </div>
              {autoPair.last_message && <p className="text-[11px] text-[var(--text-4)]">{autoPair.last_message}</p>}
            </div>
          </section>
        </div>

        {/* Right: Unified Radar & Paired Devices */}
        <div className="xl:col-span-7">
          <section className="studio-card p-4 space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold uppercase tracking-wider text-[var(--accent)]">
                {he ? `מכשירי בלוטות׳ קלאסי (${allDevices.length})` : `Bluetooth Classic Devices (${allDevices.length})`}
              </h2>
              <button
                onClick={onRefresh}
                className="text-xs px-2.5 py-1 rounded-lg bg-[var(--surface-2)] hover:bg-[var(--surface-3)] border border-[var(--border)] inline-flex items-center gap-1 cursor-pointer"
              >
                <RefreshCw className="w-3 h-3" /> {he ? "רענון" : "Refresh"}
              </button>
            </div>

            {allDevices.length === 0 ? (
              <div className="py-10 text-center space-y-2">
                <p className="text-xs text-[var(--text-3)]">
                  {he
                    ? "לא נמצאו מכשירים עדיין. לחץ על 'מצא נוקיה אוטומטית' — האפליקציה תעיר את הבלוטות׳ גם אם הוא כבוי."
                    : 'No devices listed yet. Click "Auto-Find My Phone" above — it will wake Bluetooth even if it is currently off.'}
                </p>
              </div>
            ) : (
              <div className="space-y-2.5">
                {allDevices.map((d) => (
                  <div
                    key={d.address}
                    className={`rounded-xl bg-[var(--bg)] border p-3 flex flex-wrap items-center justify-between gap-2.5 transition ${
                      d.is_likely_dumb_phone ? "border-[var(--accent)]/40" : "border-[var(--border)]"
                    }`}
                  >
                    <div className="space-y-0.5 min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        {d.is_likely_dumb_phone && <Smartphone className="w-3.5 h-3.5 text-[var(--accent)] shrink-0" />}
                        <span className="text-sm font-semibold text-[var(--text)]">{d.name || "Unnamed Device"}</span>
                        {d.is_likely_dumb_phone && (
                          <span className="text-[10px] px-2 py-0.5 rounded-full bg-[var(--accent-soft)] text-[var(--accent)] font-semibold">
                            Dumb Phone
                          </span>
                        )}
                        {d.paired && (
                          <span className="text-[10px] px-2 py-0.5 rounded-full bg-[var(--ok-soft)] text-[var(--ok)] font-medium">
                            Paired
                          </span>
                        )}
                        {d.supports_opp && (
                          <span className="text-[10px] px-2 py-0.5 rounded-full bg-indigo-500/15 text-indigo-300 font-mono">
                            OPP 0x1105
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] font-mono text-[var(--text-4)]">
                        {d.address} {d.class_of_device ? `· CoD ${d.class_of_device}` : ""}{" "}
                        {d.rssi !== undefined ? `· ${d.rssi} dBm` : ""}
                      </div>
                      {d.dumb_phone_reason && (
                        <div className="text-[10px] text-[var(--text-3)]">{d.dumb_phone_reason}</div>
                      )}
                    </div>

                    <div className="flex flex-wrap gap-1.5">
                      <button
                        onClick={() => onSelectForTransfer(d.address)}
                        className="px-2.5 py-1 rounded-lg bg-[var(--accent-soft)] text-[var(--accent)] border border-[var(--accent)]/40 text-xs font-semibold cursor-pointer"
                      >
                        {he ? "בחר למעבדה" : "Use in Lab"}
                      </button>
                      {!d.paired && (
                        <button
                          onClick={() => {
                            setPairMAC(d.address);
                            handlePair(d.address);
                          }}
                          className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] text-xs text-[var(--text-2)] cursor-pointer"
                        >
                          Pair
                        </button>
                      )}
                      {d.paired && (
                        <>
                          <button
                            onClick={() => handleProbeOPP(d.address)}
                            className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] text-xs text-[var(--text-2)] cursor-pointer"
                          >
                            Probe OPP
                          </button>
                          <button
                            onClick={() => handleLinkKey(d.address)}
                            className="px-2.5 py-1 rounded-lg bg-[var(--surface-2)] text-xs text-[var(--text-2)] inline-flex items-center gap-1 cursor-pointer"
                          >
                            <KeyRound className="w-3 h-3" /> Key
                          </button>
                          <button
                            onClick={() => handleUnpair(d.address)}
                            className="px-2.5 py-1 rounded-lg bg-[var(--err-soft)] text-[var(--err)] text-xs inline-flex items-center gap-1 cursor-pointer"
                          >
                            <Trash2 className="w-3 h-3" /> Unpair
                          </button>
                        </>
                      )}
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
