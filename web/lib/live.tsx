"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { api, type Beat, type Container, type Incident, type Monitor, type Point, type Range, type Server, type TimelineData } from "./api";

type LiveEvent =
  | { type: "open" }
  | { type: "channels" }
  | { type: "server"; data: Server }
  | { type: "monitor"; data: { monitor: Monitor; beat: Beat } }
  | { type: "containers"; data: { serverId: string; containers: Container[] } }
  | { type: "incidents" | "refresh" };

type Live = {
  ready: boolean;
  connected: boolean;
  servers: Server[];
  monitors: Monitor[];
  incidents: Incident[];
  containers: Record<string, Container[]>;
  reload: () => Promise<void>;
  subscribe: (fn: (e: LiveEvent) => void) => () => void;
};

const Ctx = createContext<Live | null>(null);

export function useLive() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useLive outside LiveProvider");
  return v;
}

/** Loads the state once and then keeps it current over one WebSocket. */
export function LiveProvider({ children }: { children: React.ReactNode }) {
  const [ready, setReady] = useState(false);
  const [connected, setConnected] = useState(true);
  const [servers, setServers] = useState<Server[]>([]);
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [incidents, setIncidents] = useState<Incident[]>([]);
  const [containers, setContainers] = useState<Record<string, Container[]>>({});
  const listeners = useRef(new Set<(e: LiveEvent) => void>());

  const reload = useCallback(async () => {
    const [s, m, i] = await Promise.all([
      api<Server[]>("GET", "/api/servers"), api<Monitor[]>("GET", "/api/monitors"), api<Incident[]>("GET", "/api/incidents"),
    ]);
    const c = await Promise.all(s.map(async (x) => [x.id, await api<Container[]>("GET", `/api/servers/${x.id}/containers`)] as const));
    setServers(s); setMonitors(m); setIncidents(i); setContainers(Object.fromEntries(c)); setReady(true);
  }, []);

  const subscribe = useCallback((fn: (e: LiveEvent) => void) => {
    listeners.current.add(fn);
    return () => { listeners.current.delete(fn); };
  }, []);

  useEffect(() => {
    let ws: WebSocket | undefined;
    let timer: ReturnType<typeof setTimeout>;
    let wait = 500;
    let closed = false;
    const emit = (e: LiveEvent) => listeners.current.forEach((fn) => fn(e));

    const connect = () => {
      ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/api/live`);
      ws.onopen = () => {
        wait = 500;
        reload().then(() => { if (!closed) { setConnected(true); emit({ type: "open" }); } }).catch(() => ws?.close());
      };
      ws.onmessage = (msg) => {
        const e = JSON.parse(msg.data) as LiveEvent;
        if (e.type === "server") setServers((l) => l.map((s) => (s.id === e.data.id ? { ...e.data, uptime: e.data.uptime ?? s.uptime } : s)));
        if (e.type === "monitor") setMonitors((l) => l.map((m) => (m.id === e.data.monitor.id ? e.data.monitor : m)));
        if (e.type === "containers") setContainers((c) => ({ ...c, [e.data.serverId]: e.data.containers }));
        if (e.type === "incidents") api<Incident[]>("GET", "/api/incidents").then(setIncidents).catch(() => {});
        if (e.type === "refresh") reload().catch(() => {});
        emit(e);
      };
      ws.onclose = () => {
        if (closed) return;
        setConnected(false);
        // a refused upgrade hides its reason; this call reveals an ended session
        api("GET", "/api/servers").catch(() => {});
        timer = setTimeout(connect, wait);
        wait = Math.min(wait * 2, 15_000);
      };
    };
    connect();
    return () => { closed = true; clearTimeout(timer); ws?.close(); };
  }, [reload]);

  const value = useMemo(
    () => ({ ready, connected, servers, monitors, incidents, containers, reload, subscribe }),
    [ready, connected, servers, monitors, incidents, containers, reload, subscribe],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export const rangeLength: Record<Range, number> = { "1h": 3600, "6h": 21600, "24h": 86400, "7d": 604800, "30d": 2592000 };

const pct = (a: number, b: number) => (b > 0 ? Math.min(100, (a / b) * 100) : 0);

function toPoint(s: Server): Point | null {
  const m = s.last;
  if (!m) return null;
  return {
    t: Math.floor(m.ts / 10) * 10, cpu: m.cpu, mem: pct(m.memUsed, m.memTotal), rx: m.rx, tx: m.tx, load: m.load1, temp: m.temp,
    disk: Math.max(0, ...m.disks.map((x) => pct(x.used, x.total))),
  };
}

/** Replaces the newest sample of the same slot or appends a new one. */
function put<T extends { t: number }>(list: T[] | undefined, v: T, from: number): T[] {
  const l = (list ?? []).filter((x) => x.t >= from);
  if (l.at(-1)?.t === v.t) l.pop();
  l.push(v);
  return l;
}

/** History of everything (or one subject) whose right edge follows the clock. */
export function useTimeline(range: Range, id?: string) {
  const { subscribe } = useLive();
  const [data, setData] = useState<TimelineData | null>(null);
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000));
  const [error, setError] = useState(false);

  useEffect(() => {
    let active = true;
    const load = () =>
      api<TimelineData>("GET", `/api/timeline?range=${range}${id ? `&id=${encodeURIComponent(id)}` : ""}`)
        .then((d) => { if (active) { setData(d); setNow(d.to); setError(false); } })
        .catch(() => { if (active) setError(true); });
    load();
    const off = subscribe((e) => {
      if (e.type === "open" || e.type === "refresh") load();
      if (range !== "1h") return;
      if (e.type === "server" && (!id || e.data.id === id) && e.data.status === "up") {
        const p = toPoint(e.data);
        if (p) setData((d) => d && { ...d, servers: { ...d.servers, [e.data.id]: put(d.servers[e.data.id], p, p.t - 3700) } });
        if (e.data.last) setNow((n) => Math.max(n, e.data.last!.ts));
      }
      if (e.type === "monitor" && (!id || e.data.monitor.id === id)) {
        const { monitor, beat } = e.data;
        setData((d) => {
          if (!d) return d;
          const slot = { ...beat, t: Math.floor(beat.t / d.step) * d.step };
          const last = d.monitors[monitor.id]?.at(-1);
          if (last?.t === slot.t) slot.ok = slot.ok && last.ok; // one failure marks the whole slot
          return { ...d, monitors: { ...d.monitors, [monitor.id]: put(d.monitors[monitor.id], slot, slot.t - 3700) } };
        });
      }
    });
    // longer ranges are averaged on the server; the short one only needs the clock
    const timer = setInterval(() => (range === "1h" ? setNow((n) => Math.max(n, Math.floor(Date.now() / 1000) - 5)) : load()), range === "1h" ? 5000 : 60_000);
    return () => { active = false; off(); clearInterval(timer); };
  }, [range, id, subscribe]);

  const fresh = data?.range === range;
  const to = data ? (fresh ? now : data.to) : now;
  const shown = data?.range ?? range;
  return { data, error, loading: !fresh, range: shown, to, from: to - rangeLength[shown], step: data?.step ?? 60 };
}
