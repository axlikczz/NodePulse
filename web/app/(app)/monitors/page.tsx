"use client";

import Link from "next/link";
import { useState } from "react";
import { MonitorForm } from "@/components/MonitorForm";
import { Empty, PageHead, StatusMark } from "@/components/ui";
import type { MinecraftInfo, Monitor } from "@/lib/api";
import { duration, ms, statusText, uptime } from "@/lib/format";
import { useLive } from "@/lib/live";

const groups: [Monitor["kind"], string][] = [["http", "Websites and APIs"], ["tls", "Certificates"], ["minecraft", "Minecraft servers"]];

export default function Monitors() {
  const { monitors } = useLive();
  const [add, setAdd] = useState(false);
  const button = <button className="btn btn-main" onClick={() => setAdd(true)}>Add monitor</button>;
  const note = (m: Monitor) => {
    if (m.status === "down" || (m.error && m.status !== "paused")) return m.error;
    if (m.kind === "minecraft" && m.info) { const i = m.info as MinecraftInfo; return `${i.online} of ${i.max} players, version ${i.version}`; }
    if (m.certExpires) return `Certificate valid for ${duration(m.certExpires - Date.now() / 1000)}`;
    return "";
  };
  return (
    <>
      <PageHead title="Monitors" lead="Websites, certificates and Minecraft servers that NodePulse checks regularly.">{monitors.length > 0 && button}</PageHead>
      {monitors.length === 0 ? <Empty title="You are not watching anything yet" text="Enter the address of a website, API, domain or Minecraft server. The first check runs right away.">{button}</Empty> : (
        <div className="flex flex-col gap-10">
          {groups.map(([kind, title]) => {
            const items = monitors.filter((m) => m.kind === kind);
            return items.length > 0 && (
              <section key={kind}>
                <h2 className="mb-4 text-xl">{title}</h2>
                <ul className="panel px-4 sm:px-6">
                  {items.map((m) => (
                    <li key={m.id} className="border-t border-line/60 first:border-0">
                      <Link href={`/monitor?id=${m.id}`} className="group grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-6 gap-y-1 py-3.5 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_110px_110px]">
                        <span className="flex min-w-0 items-center gap-3"><StatusMark status={m.status} /><span className="min-w-0"><span className="block truncate font-semibold group-hover:underline">{m.name}</span><span className="block truncate text-sm text-faint">{m.target}</span></span></span>
                        <span className="truncate text-sm text-soft max-lg:order-last max-lg:col-span-2 max-lg:pl-[26px]">{note(m) || statusText[m.status]}</span>
                        <span><span className="block text-[13px] text-faint">Response</span><span className="font-semibold">{m.status === "up" || m.status === "warn" ? ms(m.latency) : "–"}</span></span>
                        <span className="max-lg:hidden"><span className="block text-[13px] text-faint">30 days</span><span className="font-semibold">{uptime(m.uptime)}</span></span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            );
          })}
        </div>
      )}
      {add && <MonitorForm onClose={() => setAdd(false)} />}
    </>
  );
}
