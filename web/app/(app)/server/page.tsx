"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Install } from "@/components/AddServer";
import { ContainerList } from "@/components/Containers";
import { Incidents } from "@/components/Incidents";
import { Key, Lane, nearest, Plot, Timeline, useAxis, type Series } from "@/components/Timeline";
import { Confirm, Dialog, Empty, Field, Form, PageHead, ranges, Segmented, StatusMark, useToast } from "@/components/ui";
import { api, type Incident, type Point, type Range, type Server } from "@/lib/api";
import { bytes, dateTime, degrees, duration, percent, plural, rate, serverStatus, serverText, uptime } from "@/lib/format";
import { useLive, useTimeline } from "@/lib/live";

export default function Page() {
  return <Suspense><Detail /></Suspense>;
}

function Detail() {
  const id = useSearchParams().get("id") ?? "";
  const { servers, incidents, containers } = useLive();
  const s = servers.find((x) => x.id === id);
  if (!s) return <Empty title="Tento server tu není" text="Možná byl smazaný."><Link className="btn" href="/">Zpět na přehled</Link></Empty>;
  return <View key={id} s={s} outages={incidents.filter((i) => i.subjectId === id)} items={containers[id] ?? []} />;
}

const cpu: Series<Point>[] = [{ color: "var(--color-iris)", kind: "area", value: (p) => p.cpu }];
const mem: Series<Point>[] = [{ color: "var(--color-aqua)", kind: "area", value: (p) => p.mem }];
const net: Series<Point>[] = [{ color: "var(--color-clay)", kind: "area", value: (p) => p.rx }, { color: "#cdd8f2", kind: "line", value: (p) => p.tx }];
const temp: Series<Point>[] = [{ color: "#cdd8f2", kind: "line", value: (p) => p.temp }];

function niceRate(v: number) {
  let unit = 1024;
  while (v > unit * 1000) unit *= 1024;
  const n = v / unit;
  return ([1, 2, 5, 10, 20, 50, 100, 200, 500, 1000].find((x) => x >= n) ?? 1000) * unit;
}

function View({ s, outages, items }: { s: Server; outages: Incident[]; items: import("@/lib/api").Container[] }) {
  const [range, setRange] = useState<Range>("1h");
  const [dialog, setDialog] = useState<"rename" | "delete" | "token" | null>(null);
  const [name, setName] = useState(s.name);
  const [token, setToken] = useState("");
  const tl = useTimeline(range, s.id);
  const toast = useToast();
  const router = useRouter();
  const points = tl.data?.servers[s.id] ?? [];
  const m = s.last;
  const h = s.host;
  const close = () => setDialog(null);
  const netMax = niceRate(Math.max(1, ...points.map((p) => Math.max(p.rx, p.tx))));
  const facts: [string, React.ReactNode][] = [
    ...(h ? [["Systém", h.os], ["Procesor", `${h.model || h.arch}, ${plural(h.cores, "jádro", "jádra", "jader")}`], ["Jádro systému", h.kernel]] as [string, string][] : []),
    ...(m && s.status === "up" ? [["Běží bez restartu", duration(m.uptime)], ["Zátěž za minutu", m.load1.toLocaleString("cs-CZ", { maximumFractionDigits: 2 })]] as [string, string][] : []),
    ["Dostupnost za 30 dní", uptime(s.uptime)],
  ];
  return (
    <>
      <PageHead title={s.name} lead={<span className="inline-flex items-center gap-2"><StatusMark status={serverStatus(s)} label={serverText(s)} />{serverText(s)}{s.status === "down" && `, naposledy se ozval ${dateTime(s.lastSeen)}`}</span>}>
        <button className="btn btn-quiet" onClick={() => { setName(s.name); setDialog("rename"); }}>Přejmenovat</button>
        {!s.local && <button className="btn btn-quiet" onClick={() => { setToken(""); setDialog("token"); }}>{s.status === "pending" ? "Připojit" : "Znovu připojit"}</button>}
        <button className="btn btn-quiet" onClick={() => setDialog("delete")}>Smazat</button>
      </PageHead>

      {s.status === "pending" && !m ? s.local ? <Empty title="Čekám na místního agenta" text="Agent se připojí automaticky. Pokud se data neobjeví, zkontrolujte docker compose logs agent." /> : <Empty title="Server ještě neposlal žádná data" text="Nainstalujte na něj agenta. Vytvořím nový příkaz s tokenem."><button className="btn btn-main" onClick={() => { setToken(""); setDialog("token"); }}>Zobrazit příkaz</button></Empty> : <>
        <dl className="mb-8 grid grid-cols-2 gap-x-8 gap-y-4 lg:flex lg:flex-wrap">
          {facts.map(([k, v]) => <div key={k} className="min-w-0"><dt className="text-sm text-faint">{k}</dt><dd className="font-medium break-words">{v}</dd></div>)}
        </dl>
        <div className="mb-4"><Segmented label="Období" value={range} options={ranges} onChange={setRange} /></div>
        <Timeline {...tl} label={`Vytížení serveru ${s.name}`} legend={<><Key color="var(--color-clay)" kind="area">Příjem ze sítě</Key><Key color="#cdd8f2" kind="line">Odesílání do sítě</Key><Key color="var(--color-bad)" kind="outage">Výpadek</Key></>}>
          <Metric index={0} title="Procesor" points={points} series={cpu} max={100} top={"100\u00a0%"} outages={outages} live={s.status === "up"} show={(p) => percent(p.cpu)} />
          <Metric index={1} title="Paměť" note={m ? `${bytes(m.memUsed)} z ${bytes(m.memTotal)}` : ""} points={points} series={mem} max={100} top={"100\u00a0%"} outages={outages} live={s.status === "up"} show={(p) => percent(p.mem)} />
          <Metric index={2} title="Síť" points={points} series={net} max={netMax} top={rate(netMax)} outages={outages} live={s.status === "up"} small show={(p) => <>Příjem {rate(p.rx)}<br />Odesílání {rate(p.tx)}</>} />
          {points.some((p) => p.temp !== null) && <Metric index={3} title="Teplota" points={points} series={temp} max={100} top={"100\u00a0°C"} outages={outages} live={s.status === "up"} show={(p) => (p.temp === null ? "–" : degrees(p.temp))} />}
        </Timeline>

        {m && m.disks.length > 0 && <section className="mt-12">
          <h2 className="mb-4 text-xl">Disky</h2>
          <ul className="panel grid gap-x-10 gap-y-5 p-4 sm:p-6 lg:grid-cols-2">
            {m.disks.map((d) => {
              const p = d.total ? (d.used / d.total) * 100 : 0;
              return (
                <li key={d.mount} className="min-w-0">
                  <div className="mb-2 flex items-baseline justify-between gap-4"><span className="truncate font-semibold" title={d.mount}>{d.mount}</span><span className="text-sm whitespace-nowrap text-soft">{bytes(d.used)} z {bytes(d.total)}, <span className="text-ink">{percent(p)}</span></span></div>
                  <div className="h-2.5 overflow-hidden rounded-full bg-sea"><div className={`fill-in h-full rounded-full ${p >= 95 ? "bg-bad" : p >= 85 ? "bg-warn" : "bg-aqua"}`} style={{ width: `${p}%` }} /></div>
                  {p >= 85 && <p className="mt-1.5 text-sm">{p >= 95 ? "Disk je téměř plný." : "Místo na disku dochází."}</p>}
                </li>
              );
            })}
          </ul>
        </section>}

        <section className="mt-12">
          <h2 className="mb-1 text-xl">Kontejnery</h2>
          <p className="mb-4 text-soft">{!h?.docker ? "Docker na tomto serveru neběží, nebo k němu agent nemá přístup." : !h.control ? "Jen pro čtení. Ovládání povolíte v nastavení agenta proměnnou NODEPULSE_DOCKER_CONTROL=true." : "Kontejnery můžete spouštět, zastavovat a restartovat."}</p>
          {items.length > 0 && <ContainerList server={s} items={items} />}
        </section>

        {outages.length > 0 && <section className="mt-12"><h2 className="mb-4 text-xl">Výpadky za 90 dní</h2><Incidents items={outages} named={false} /></section>}
      </>}

      {dialog === "rename" && <Dialog title="Přejmenovat server" onClose={close}>
        <Form label="Přejmenovat" busyLabel="Ukládám…" onCancel={close} submit={async () => { await api("PATCH", `/api/servers/${s.id}`, { name }); toast("Server je přejmenovaný"); close(); }}>
          <Field label="Název"><input className="field" autoFocus required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} /></Field>
        </Form>
      </Dialog>}
      {dialog === "delete" && <Confirm title={`Smazat ${s.name}?`} text="Smaže se i celá historie serveru. Nejde to vrátit. Agent na serveru zůstane nainstalovaný, ale přestane se připojovat." label="Smazat server" busyLabel="Mažu…" onClose={close}
        action={async () => { await api("DELETE", `/api/servers/${s.id}`); router.push("/"); toast("Server je smazaný"); }} />}
      {dialog === "token" && <Dialog title={`Připojte ${s.name}`} onClose={close}>
        {token ? <Install id={s.id} token={token} onClose={close} /> : (
          <Form label="Vytvořit nový příkaz" busyLabel="Vytvářím…" onCancel={close} submit={async () => setToken((await api<{ token: string }>("POST", `/api/servers/${s.id}/token`)).token)}>
            <p className="text-soft">Vytvoří se nový token a dosavadní přestane platit. Historie serveru zůstane.</p>
          </Form>
        )}
      </Dialog>}
    </>
  );
}

function Metric({ title, note, points, series, max, top, outages, live, small, index, show }: {
  index: number; title: string; note?: string; points: Point[]; series: Series<Point>[]; max: number; top: string; outages: Incident[]; live: boolean; small?: boolean; show: (p: Point) => React.ReactNode;
}) {
  const { hover, step } = useAxis();
  const p = hover === null ? (live ? points.at(-1) : null) : nearest(points, hover, step);
  return (
    <Lane index={index} height={124} grid={top} outages={outages}
      name={<div className="lg:py-3"><p className="font-semibold">{title}</p>{note && <p className="text-sm text-faint">{note}</p>}</div>}
      value={<span className={small ? "text-sm" : "text-2xl font-semibold"}>{p ? show(p) : <span className="text-sm font-normal text-faint">bez dat</span>}</span>}>
      <Plot points={points} series={series} max={max} live={live} />
    </Lane>
  );
}
