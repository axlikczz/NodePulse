"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Days } from "@/components/Days";
import { Incidents } from "@/components/Incidents";
import { MonitorForm } from "@/components/MonitorForm";
import { Beats, Key, Lane, nearest, Timeline, useAxis } from "@/components/Timeline";
import { Confirm, Empty, PageHead, ranges, Segmented, StatusMark, useAction, useToast } from "@/components/ui";
import { api, type Beat, type Day, type Incident, type MinecraftInfo, type Monitor, type Range, type TlsInfo } from "@/lib/api";
import { date, dateTime, duration, ms, statusText, uptime } from "@/lib/format";
import { useLive, useTimeline } from "@/lib/live";

export default function Page() {
  return <Suspense><Detail /></Suspense>;
}

function Detail() {
  const id = useSearchParams().get("id") ?? "";
  const { monitors, incidents } = useLive();
  const m = monitors.find((x) => x.id === id);
  if (!m) return <Empty title="This monitor is not here" text="It may have been deleted."><Link className="btn" href="/monitors">Back to monitors</Link></Empty>;
  return <View key={id} m={m} outages={incidents.filter((i) => i.subjectId === id)} />;
}

function View({ m, outages }: { m: Monitor; outages: Incident[] }) {
  const [range, setRange] = useState<Range>("1h");
  const [dialog, setDialog] = useState<"edit" | "delete" | null>(null);
  const [days, setDays] = useState<Day[]>([]);
  const tl = useTimeline(range, m.id);
  const act = useAction();
  const toast = useToast();
  const router = useRouter();
  useEffect(() => { api<Day[]>("GET", `/api/monitors/${m.id}/days`).then(setDays).catch(() => {}); }, [m.id, m.lastCheck]);

  const facts: [string, React.ReactNode][] = [["30-day availability", uptime(m.uptime)]];
  if (m.lastCheck) facts.unshift(["Last check", dateTime(m.lastCheck)]);
  if (m.certExpires) facts.push(["Certificate valid until", `${date(m.certExpires)} (${m.certExpires * 1000 > Date.now() ? `${duration(m.certExpires - Date.now() / 1000)} left` : "expired"})`]);
  if (m.kind === "tls" && m.info) facts.push(["Issued by", (m.info as TlsInfo).issuer]);
  if (m.kind === "minecraft" && m.info) { const i = m.info as MinecraftInfo; facts.push(["Players", `${i.online} of ${i.max}`], ["Version", i.version], ["Server description", i.motd || "–"]); }
  const error = m.status !== "paused" && m.error;
  return (
    <>
      <PageHead title={m.name} lead={<><span className="inline-flex items-center gap-2"><StatusMark status={m.status} />{statusText[m.status]}</span><span className="block break-all">{m.kind === "http" ? <a className="link" href={m.target} target="_blank" rel="noreferrer">{m.target}</a> : m.target}</span></>}>
        {!m.paused && <button className="btn" onClick={() => act(() => api("POST", `/api/monitors/${m.id}/check`), "Check started")}>Check now</button>}
        <button className={`btn ${m.paused ? "" : "btn-quiet"}`} onClick={() => act(() => api("POST", `/api/monitors/${m.id}/pause`, { paused: !m.paused }), m.paused ? "Monitor resumed" : "Monitor paused")}>{m.paused ? "Resume" : "Pause"}</button>
        <button className="btn btn-quiet" onClick={() => setDialog("edit")}>Edit</button>
        <button className="btn btn-quiet" onClick={() => setDialog("delete")}>Delete</button>
      </PageHead>
      {error && <p className="mb-8 rounded-xl bg-bad/15 px-4 py-3">Last error: {error}.</p>}
      <dl className="mb-8 grid grid-cols-2 gap-x-8 gap-y-4 lg:flex lg:flex-wrap">{facts.map(([k, v]) => <div key={k} className="min-w-0"><dt className="text-sm text-faint">{k}</dt><dd className="font-medium break-words">{v}</dd></div>)}</dl>

      <div className="mb-4"><Segmented label="Time range" value={range} options={ranges} onChange={setRange} /></div>
      <Timeline {...tl} label={`Response time of ${m.name}`} legend={<><Key color="#258bff" kind="bar">Response time</Key><Key color="var(--color-bad)" kind="outage">Outage</Key></>}>
        <Response m={m} beats={tl.data?.monitors[m.id] ?? []} outages={outages} />
      </Timeline>

      {days.length > 0 && <section className="mt-12"><h2 className="mb-4 text-xl">Daily availability</h2><div className="panel p-4 sm:p-6"><Days days={days} label={m.name} /></div></section>}
      {outages.length > 0 && <section className="mt-12"><h2 className="mb-4 text-xl">Outages in the last 90 days</h2><Incidents items={outages} named={false} /></section>}

      {dialog === "edit" && <MonitorForm monitor={m} onClose={() => setDialog(null)} />}
      {dialog === "delete" && <Confirm title={`Delete ${m.name}?`} text="The whole check history is deleted too. This cannot be undone." label="Delete monitor" busyLabel="Deleting…" onClose={() => setDialog(null)}
        action={async () => { await api("DELETE", `/api/monitors/${m.id}`); router.push("/monitors"); toast("Monitor deleted"); }} />}
    </>
  );
}

function Response({ m, beats, outages }: { m: Monitor; beats: Beat[]; outages: Incident[] }) {
  const { hover, from, to, step } = useAxis();
  const at = hover === null ? beats.at(-1) : nearest(beats, hover, Math.max(step, m.interval));
  const ok = beats.filter((b) => b.latency !== null).map((b) => b.latency!);
  return (
    <Lane height={140} outages={outages}
      name={<div className="lg:py-3"><p className="font-semibold">Response</p>{ok.length > 0 && <p className="text-sm text-faint">average {ms(ok.reduce((a, b) => a + b, 0) / ok.length)}, highest {ms(Math.max(...ok))}</p>}</div>}
      value={<span className="text-2xl font-semibold">{at ? (at.latency === null ? "outage" : ms(at.latency)) : <span className="text-sm font-normal text-faint">no data</span>}</span>}>
      <Beats beats={beats} from={from} to={to} step={step} />
    </Lane>
  );
}
