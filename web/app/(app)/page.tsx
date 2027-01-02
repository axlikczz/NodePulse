"use client";

import Link from "next/link";
import { useState } from "react";
import { AddServer } from "@/components/AddServer";
import { MonitorForm } from "@/components/MonitorForm";
import { Beats, Key, Lane, nearest, Plot, Timeline, useAxis, type Series } from "@/components/Timeline";
import { PixelHorizon } from "@/components/PixelHorizon";
import { Glide } from "@/components/motion";
import { Empty, PageHead, ranges, Segmented, StatusMark } from "@/components/ui";
import type { Beat, Incident, MinecraftInfo, Monitor, Point, Range, Server, Status } from "@/lib/api";
import { duration, list, ms, percent, plural, serverStatus, serverText } from "@/lib/format";
import { useLive, useTimeline } from "@/lib/live";

const usage: Series<Point>[] = [
  { color: "var(--color-iris)", kind: "area", value: (p) => p.cpu },
  { color: "var(--color-aqua)", kind: "line", value: (p) => p.mem },
];

const statusOf = (x: Server | Monitor) => ("target" in x ? x.status : serverStatus(x));
const urgency: Record<Status, number> = { down: 0, warn: 1, up: 2, pending: 2, paused: 3 };
const byUrgency = (a: Server | Monitor, b: Server | Monitor) => urgency[statusOf(a)] - urgency[statusOf(b)];

export default function Overview() {
  const { servers, monitors, incidents, containers } = useLive();
  const [range, setRange] = useState<Range>("1h");
  const [add, setAdd] = useState<"server" | "monitor" | null>(null);
  const tl = useTimeline(range);
  const [query, setQuery] = useState("");
  const [state, setState] = useState("");
  const term = query.trim().toLocaleLowerCase("en");
  const matches = (item: Server | Monitor) =>
    (!state || statusOf(item) === state) &&
    [item.name, "target" in item ? item.target : item.host?.hostname].some(
      (value) => value?.toLocaleLowerCase("en").includes(term),
    );
  const visibleServers = servers.filter(matches);
  const visibleMonitors = monitors.filter(matches);

  const down = [...servers, ...monitors].filter((x) => x.status === "down").map((x) => x.name);
  const waiting = servers.length + monitors.length > 0 && [...servers, ...monitors].every((x) => x.status === "pending");
  const running = Object.values(containers).flat().filter((c) => c.state === "running").length;
  const watched = [
    servers.length && plural(servers.length, "server", "servers"),
    monitors.length && plural(monitors.length, "website or service", "websites and services"),
    running && plural(running, "running container", "running containers"),
  ].filter((x) => typeof x === "string");
  const empty = servers.length + monitors.length === 0;
  const expiring = monitors.filter((m) => m.status === "warn").map((m) => m.name);
  const fullDisks = servers.filter((s) => serverStatus(s) === "warn").map((s) => s.name);
  const title = empty ? "Nothing here yet" : down.length > 3 ? `${plural(down.length, "thing is", "things are")} down` : down.length > 0 ? `${list(down)} ${down.length === 1 ? "is" : "are"} down` : waiting ? "Waiting for the first data" : fullDisks.length && expiring.length ? "Something needs attention" : fullDisks.length ? "Running out of disk space" : expiring.length ? (expiring.length === 1 ? "A certificate expires soon" : "Certificates expire soon") : [...servers, ...monitors].every(x => x.status === "paused") ? "Monitoring paused" : [...servers, ...monitors].some(x => x.status === "pending") ? "Waiting for more data" : "Everything is running";

  const ridges = servers.map((s) => (tl.data?.servers[s.id] ?? []).slice(-120).map((p) => Math.min(1, p.cpu / 100 + 0.08))).filter((r) => r.length > 1);
  const beat = servers.reduce((n, s) => n + (s.last?.ts ?? 0), 0);

  const actions = <>
    <button className="btn" onClick={() => setAdd("monitor")}><svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden><rect x="1" y="2" width="18" height="13" rx="2"/><path d="M10 15v3m-4 0h8"/></svg>Add monitor</button>
    <button className="btn btn-main" onClick={() => setAdd("server")}><span aria-hidden className="text-xl">+</span>Add server</button>
  </>;
  return (
    <>
      <div className="overview-hero relative pb-32 sm:pb-36">
      <PixelHorizon ridges={ridges} beat={beat} className="absolute bottom-0 -z-10 h-[246px]" />

      <PageHead title={title} lead={empty ? undefined : `You are watching ${list(watched)}.${expiring.length ? ` Expiring soon: ${list(expiring)}.` : ""}${fullDisks.length ? ` Disk almost full: ${list(fullDisks)}.` : ""}`}>{!empty && actions}</PageHead>
      </div>
      {empty ? <Empty title="Start with your first server or website" text="Install a small agent on a server with one command. For a website, certificate or Minecraft server, just enter its address.">{actions}</Empty> : <>
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3"><Segmented label="Time range" value={range} options={ranges} onChange={setRange} />
          <div className="flex w-full gap-2 sm:w-auto">
            <label className="relative min-w-0 flex-1">
              <svg className="absolute top-3 left-3 text-soft" width="18" height="18" viewBox="0 0 20 20" stroke="currentColor" strokeWidth="1.8" fill="none" aria-hidden><circle cx="8" cy="8" r="6"/><path d="m13 13 6 6"/></svg>
              <input type="search" className="field pl-10 sm:max-w-64" aria-label="Search servers and monitors" placeholder="Search…" value={query} onChange={(e) => setQuery(e.target.value)} />
            </label>
            <select className="field w-auto" aria-label="State" value={state} onChange={(e) => setState(e.target.value)}>
              <option value="">All states</option>
              <option value="up">Up</option><option value="down">Down</option>
              <option value="warn">Warning</option><option value="pending">Waiting for data</option>
              <option value="paused">Paused</option>
            </select>
          </div>
        </div>
        {tl.error && !tl.data && <p role="alert" className="mb-4">The history could not be loaded. It will be retried when new data arrives.</p>}
        {!visibleServers.length && !visibleMonitors.length ?
          <Empty title="No matches" text="Try another name, address or state.">
            <button className="btn" onClick={() => { setQuery(""); setState(""); }}>Clear filters</button>
          </Empty> : <Timeline {...tl} label="Shared timeline of servers and websites" legend={<>
          {visibleServers.length > 0 && <><Key color="var(--color-iris)" kind="area">CPU</Key><Key color="var(--color-aqua)" kind="line">RAM</Key></>}
          {visibleMonitors.length > 0 && <Key color="#258bff" kind="bar">Response time</Key>}
          <Key color="var(--color-bad)" kind="outage">Outage</Key>
        </>}>
          {[...visibleServers, ...visibleMonitors].sort(byUrgency).map((x, i) => {
            const outages = incidents.filter((o) => o.subjectId === x.id);
            return "target" in x
              ? <MonitorLane index={i} key={x.id} monitor={x} beats={tl.data?.monitors[x.id] ?? []} outages={outages} />
              : <ServerLane index={i} key={x.id} server={x} points={tl.data?.servers[x.id] ?? []} outages={outages} />;
          })}
        </Timeline>}
      </>}
      {add === "server" && <AddServer onClose={() => setAdd(null)} />}
      {add === "monitor" && <MonitorForm onClose={() => setAdd(null)} />}
    </>
  );
}

function Name({ href, status, label, name, detail }: { href: string; status: Status; label?: string; name: string; detail: string }) {
  return (
    <Link href={href} className="group flex min-w-0 items-center gap-3 py-1">
      <StatusMark status={status} label={label} />
      <span className="min-w-0"><span className="block truncate font-semibold group-hover:underline" title={name}>{name}</span><span className="block truncate text-sm text-faint" title={detail}>{detail}</span></span>
    </Link>
  );
}

const Num = ({ label, children }: { label: string; children: React.ReactNode }) => <span className="inline-block min-w-[68px] max-lg:ml-3 max-lg:min-w-0"><span className="block text-[13px] leading-tight text-faint">{label}</span><span className="text-lg leading-tight font-semibold">{children}</span></span>;

function ServerLane({ server: s, points, outages, index }: { index: number; server: Server; points: Point[]; outages: Incident[] }) {
  const { hover, step } = useAxis();
  const at = hover === null ? null : nearest(points, hover, step);
  const live = s.last && s.status === "up" ? { cpu: s.last.cpu, mem: s.last.memTotal ? (s.last.memUsed / s.last.memTotal) * 100 : 0 } : null;
  const v = hover === null ? live : at;
  const detail = s.status === "down" ? `silent for ${duration(Date.now() / 1000 - s.lastSeen)}` : s.status === "pending" ? "waiting for the agent" : s.fullDisks?.length ? `running out of space on ${s.fullDisks[0]}` : s.host?.hostname ?? "";
  return (
    <Lane index={index} height={64} outages={outages} name={<Name href={`/server?id=${s.id}`} status={serverStatus(s)} label={serverText(s)} name={s.name} detail={detail} />}
      value={v ? <><Num label="CPU"><Glide value={v.cpu} format={percent} instant={hover !== null} /></Num><Num label="RAM"><Glide value={v.mem} format={percent} instant={hover !== null} /></Num></> : <span className="text-sm text-faint">{hover !== null ? "no data" : s.status === "down" ? "unreachable" : ""}</span>}>
      <Plot points={points} series={usage} max={100} live={s.status === "up"} />
    </Lane>
  );
}

function MonitorLane({ monitor: m, beats, outages, index }: { index: number; monitor: Monitor; beats: Beat[]; outages: Incident[] }) {
  const { hover, from, to, step } = useAxis();
  const at = hover === null ? null : nearest(beats, hover, Math.max(step, m.interval));
  const game = m.kind === "minecraft" && m.info ? (m.info as MinecraftInfo) : null;
  let value: React.ReactNode = <span className="text-sm text-faint">{hover !== null ? "no data" : ""}</span>;
  if (at) value = at.latency !== null ? <Num label={at.ok ? "Response" : "Failed"}>{ms(at.latency)}</Num> : <span className="text-sm">no response</span>;
  else if (hover === null && m.status === "down") value = <span className="line-clamp-2 text-sm" title={m.error}>{m.error}</span>;
  else if (hover === null && (m.status === "up" || m.status === "warn")) value = <><Num label="Response"><Glide value={m.latency} format={ms} /></Num>{game && <Num label="Players">{game.online}/{game.max}</Num>}</>;
  return (
    <Lane index={index} height={48} outages={outages} name={<Name href={`/monitor?id=${m.id}`} status={m.status} name={m.name} detail={m.target.replace(/^https?:\/\//, "").replace(/\/$/, "")} />} value={value}>
      <Beats beats={beats} from={from} to={to} step={step} />
    </Lane>
  );
}
