import React, { useState } from "react";
import {
  BluetoothSearching,
  KeyRound,
  Link2,
  RefreshCw,
  Trash2,
  Wrench,
  Edit3,
  Radio,
} from "lucide-react";
import { api } from "../api";
import type { AdapterInfo, AutoPairStatus, DeviceInfo } from "../types";

interface Props {
  adapter: AdapterInfo;
  paired: DeviceInfo[];
  discovered: DeviceInfo[];
  autoPair: AutoPairStatus;
  onSelectForTransfer: (mac: string) => void;
  onRefresh: () => void;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}

export const PairingPanel: React.FC<Props> = ({
  adapter,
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
  const [pairMAC, setPairMAC] = useState("");
  const [pairPIN, setPairPIN] = useState("0000");
  const [requireMITM, setRequireMITM] = useState(false);
  const [autoAccept, setAutoAccept] = useState(true);
  const [trust, setTrust] = useState(true);
  const [pairing, setPairing] = useState(false);
  const [autoCode, setAutoCode] = useState("");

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
      onNotice(`Radio mode updated: connectable=${connectable}, discoverable=${discoverable}`);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleRecover = async () => {
    try {
      const res = await api.recoverRadio();
      onNotice(res.message);
      onRefresh();
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  const handleScan = async () => {
    setScanning(true);
    try {
      const found = await api.scanDevices(8);
      onNotice(`Classic BR/EDR inquiry complete: found ${found.length} device(s).`);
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
      onNotice(
        res.available
          ? `Link Key for ${mac}: ${res.key_hex} (${res.source})`
          : `${mac}: ${res.note || "Link key unavailable"}`
      );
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
        onNotice(`Watching every 5s for phone renamed to "${code}" (10 min expiry).`);
      }
    } catch (e: unknown) {
      onError(e instanceof Error ? e.message : String(e));
    }
  };

  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
      {/* Local Adapter Identity & Presented Name */}
      <div className="xl:col-span-5 space-y-4">
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
              Local Adapter & Presented Name
            </h2>
            <button
              onClick={handleRecover}
              className="text-xs px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 border border-slate-700 inline-flex items-center gap-1"
            >
              <Wrench className="w-3.5 h-3.5" /> Recover Radio
            </button>
          </div>

          <div className="grid grid-cols-2 gap-2 text-xs bg-slate-950 rounded-lg p-3 border border-slate-800 font-mono">
            <div>
              <span className="text-slate-500 block font-sans">Backend</span>
              <span className="text-slate-200">{adapter.os.toUpperCase()}</span>
            </div>
            <div>
              <span className="text-slate-500 block font-sans">Local MAC</span>
              <span className="text-sky-300">{adapter.address || "N/A"}</span>
            </div>
            <div>
              <span className="text-slate-500 block font-sans">Presented Name</span>
              <span className="text-emerald-300">{adapter.presented_name || "N/A"}</span>
            </div>
            <div>
              <span className="text-slate-500 block font-sans">Radio State</span>
              <span className={adapter.power_state === "on" ? "text-emerald-400" : "text-amber-400"}>
                {adapter.power_state} ({adapter.discoverable ? "Discoverable" : adapter.connectable ? "Connectable" : "Off"})
              </span>
            </div>
          </div>

          <div className="space-y-1.5">
            <label className="text-xs text-slate-400 flex items-center gap-1.5">
              <Edit3 className="w-3.5 h-3.5" />
              Computer Name Presented During Pairing Request
            </label>
            <div className="flex gap-2">
              <input
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="e.g. NokiaTestPC"
                className="flex-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
              />
              <button
                onClick={handleRename}
                className="px-3 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 text-xs font-semibold"
              >
                {adapter.can_rename_live ? "Apply Live" : "Explain / Test"}
              </button>
            </div>
            {adapter.rename_note && <p className="text-[11px] text-slate-400">{adapter.rename_note}</p>}
          </div>

          <div className="flex gap-2 pt-1">
            <button
              onClick={() => handleMode(true, false)}
              className={`flex-1 py-1.5 text-xs rounded-lg border ${
                adapter.connectable && !adapter.discoverable
                  ? "bg-sky-500/20 border-sky-500 text-sky-300"
                  : "bg-slate-950 border-slate-800 text-slate-400"
              }`}
            >
              Connectable Only (btserver def)
            </button>
            <button
              onClick={() => handleMode(true, true)}
              className={`flex-1 py-1.5 text-xs rounded-lg border ${
                adapter.discoverable
                  ? "bg-emerald-500/20 border-emerald-500 text-emerald-300"
                  : "bg-slate-950 border-slate-800 text-slate-400"
              }`}
            >
              Discoverable + Connectable
            </button>
          </div>
        </section>

        {/* Pairing Lab & Auto-Pair */}
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
            Pairing Lab (SSP & Legacy PIN)
          </h2>

          <div className="grid grid-cols-3 gap-2">
            <div className="col-span-2">
              <label className="text-xs text-slate-400">Target Phone MAC</label>
              <input
                value={pairMAC}
                onChange={(e) => setPairMAC(e.target.value)}
                placeholder="AA:BB:CC:DD:EE:FF"
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
              />
            </div>
            <div>
              <label className="text-xs text-slate-400">Legacy PIN</label>
              <input
                value={pairPIN}
                onChange={(e) => setPairPIN(e.target.value)}
                className="w-full mt-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-sm font-mono"
              />
            </div>
          </div>

          <div className="flex flex-wrap gap-4 text-xs text-slate-300">
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" checked={requireMITM} onChange={(e) => setRequireMITM(e.target.checked)} className="accent-sky-500" />
              Require MITM (def: off)
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" checked={autoAccept} onChange={(e) => setAutoAccept(e.target.checked)} className="accent-sky-500" />
              In-Process Auto-Accept
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" checked={trust} onChange={(e) => setTrust(e.target.checked)} className="accent-sky-500" />
              Trust Device (BlueZ)
            </label>
          </div>

          <button
            disabled={pairing}
            onClick={() => handlePair()}
            className="w-full py-2 rounded-lg bg-sky-500 hover:bg-sky-400 disabled:opacity-50 text-slate-950 text-sm font-semibold inline-flex items-center justify-center gap-2"
          >
            <Link2 className="w-4 h-4" />
            {pairing ? "Pairing..." : "Pair Device"}
          </button>

          <div className="border-t border-slate-800 pt-3 space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-300">
                btserver 6-Digit Auto-Pair Watcher (5s poll)
              </span>
              {autoPair.active && (
                <span className="text-[11px] text-emerald-400 inline-flex items-center gap-1">
                  <Radio className="w-3 h-3 animate-pulse" /> Active: {autoPair.code}
                </span>
              )}
            </div>
            <div className="flex gap-2">
              <input
                value={autoCode}
                onChange={(e) => setAutoCode(e.target.value)}
                placeholder="6-digit code (blank = random)"
                className="flex-1 rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono"
              />
              <button
                onClick={handleAutoPairToggle}
                className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${
                  autoPair.active
                    ? "bg-rose-600 hover:bg-rose-500 text-white"
                    : "bg-slate-800 hover:bg-slate-700 text-slate-100 border border-slate-700"
                }`}
              >
                {autoPair.active ? "Stop Watch" : "Start Watch"}
              </button>
            </div>
            {autoPair.last_message && <p className="text-[11px] text-slate-400">{autoPair.last_message}</p>}
          </div>
        </section>
      </div>

      {/* Right: Paired Devices & Classic Inquiry Scanner */}
      <div className="xl:col-span-7 space-y-4">
        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
              Paired Classic Devices ({paired.length})
            </h2>
            <button
              onClick={onRefresh}
              className="text-xs px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 border border-slate-700 inline-flex items-center gap-1"
            >
              <RefreshCw className="w-3.5 h-3.5" /> Refresh
            </button>
          </div>

          {paired.length === 0 ? (
            <p className="text-xs text-slate-500 py-3">No paired Bluetooth Classic devices found.</p>
          ) : (
            <div className="space-y-2">
              {paired.map((d) => (
                <div
                  key={d.address}
                  className="rounded-lg bg-slate-950 border border-slate-800 p-3 flex flex-wrap items-center justify-between gap-2"
                >
                  <div>
                    <div className="text-sm font-medium text-slate-100">{d.name || "Unnamed Phone"}</div>
                    <div className="text-xs font-mono text-slate-400">
                      {d.address} {d.class_of_device ? `· CoD ${d.class_of_device}` : ""}
                      {d.trusted ? " · Trusted" : ""}
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    <button
                      onClick={() => onSelectForTransfer(d.address)}
                      className="px-2.5 py-1 rounded-md bg-sky-500/20 hover:bg-sky-500/30 text-sky-300 border border-sky-500/40 text-xs font-medium"
                    >
                      Use in Lab
                    </button>
                    <button
                      onClick={() => handleProbeOPP(d.address)}
                      className="px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs"
                    >
                      Probe OPP
                    </button>
                    <button
                      onClick={() => handleLinkKey(d.address)}
                      className="px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs inline-flex items-center gap-1"
                    >
                      <KeyRound className="w-3 h-3" /> Key
                    </button>
                    <button
                      onClick={() => handleUnpair(d.address)}
                      className="px-2.5 py-1 rounded-md bg-rose-950/60 hover:bg-rose-900/60 text-rose-300 border border-rose-800/60 text-xs inline-flex items-center gap-1"
                    >
                      <Trash2 className="w-3 h-3" /> Unpair
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-sky-400">
              Bluetooth Classic (BR/EDR) Inquiry Scan
            </h2>
            <button
              disabled={scanning}
              onClick={handleScan}
              className="px-3 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 disabled:opacity-50 text-slate-950 text-xs font-semibold inline-flex items-center gap-1.5"
            >
              <BluetoothSearching className={`w-3.5 h-3.5 ${scanning ? "animate-pulse" : ""}`} />
              {scanning ? "Scanning (8s)..." : "Scan Nearby Phones"}
            </button>
          </div>

          {discovered.length === 0 ? (
            <p className="text-xs text-slate-500 py-3">
              Click &ldquo;Scan Nearby Phones&rdquo; while your Nokia phone is in Bluetooth visibility mode.
            </p>
          ) : (
            <div className="space-y-2">
              {discovered.map((d) => (
                <div
                  key={d.address}
                  className="rounded-lg bg-slate-950 border border-slate-800 p-2.5 flex items-center justify-between gap-2"
                >
                  <div>
                    <div className="text-sm text-slate-100">{d.name || "Unknown Classic Device"}</div>
                    <div className="text-xs font-mono text-slate-400">
                      {d.address} {d.rssi !== undefined ? `· ${d.rssi} dBm` : ""}{" "}
                      {d.paired ? "· Paired" : "· Unpaired"}
                    </div>
                  </div>
                  <div className="flex gap-1.5">
                    <button
                      onClick={() => {
                        setPairMAC(d.address);
                        handlePair(d.address);
                      }}
                      className="px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-xs text-sky-300"
                    >
                      Pair
                    </button>
                    <button
                      onClick={() => onSelectForTransfer(d.address)}
                      className="px-2.5 py-1 rounded-md bg-slate-800 hover:bg-slate-700 text-xs text-slate-200"
                    >
                      Target
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
};
