"use client";

import { useEffect, useState } from "react";
import { Days } from "@/components/Days";
import { StatusMark } from "@/components/ui";
import { api, ApiError, type PublicPage } from "@/lib/api";
import { clock, dateTime, duration, statusText, uptime } from "@/lib/format";

/** Public page; the Go server answers every /s/<name> with this file. */
export default function PublicStatus() {
  const [page, setPage] = useState<PublicPage | null>(null);
  const [error, setError] = useState<"missing" | "offline" | null>(null);
  useEffect(() => {
    const slug = location.pathname.split("/")[2] ?? "";
    const load = () => api<PublicPage>("GET", `/api/public/status/${encodeURIComponent(slug)}`)
      .then((p) => { setPage(p); setError(null); document.title = p.title; })
      .catch((e) => setError(e instanceof ApiError && e.status === 404 ? "missing" : "offline"));
    load();
    const t = setInterval(load, 30_000);
    return () => clearInterval(t);
  }, []);

  if (!page) return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-3 px-5" aria-busy={!error}>
      {error && <><h1 className="text-3xl">{error === "missing" ? "This status page does not exist" : "The status could not be loaded"}</h1><p className="text-soft">{error === "missing" ? "Check the address or ask for a new link." : "It will be retried shortly."}</p></>}
    </main>
  );
  const down = page.items.filter((i) => i.status === "down").length;
  const known = page.items.some((i) => i.status === "up");
  const state = down === 0 ? (known ? "All systems operational" : "No data yet") : down === page.items.length ? "Services are down" : "Some services are down";
  return (
    <main className="mx-auto max-w-[760px] px-4 py-10 sm:px-6 sm:py-16">
      <p className="text-lg font-semibold">{page.title}</p>
      <h1 className="mt-3 flex items-center gap-4 text-[clamp(1.9rem,1.3rem+2.6vw,3rem)]"><StatusMark size={30} status={down ? "down" : known ? "up" : "pending"} />{state}</h1>
      {page.description && <p className="mt-4 max-w-[65ch] whitespace-pre-line text-soft">{page.description}</p>}
      {error && <p role="status" className="mt-6 rounded-xl bg-warn/15 px-4 py-3">The status cannot be refreshed right now. The data shown is from {clock(page.updatedAt)}.</p>}
      <ul className="panel mt-10 px-4 sm:px-6">
        {page.items.map((i, n) => (
          <li key={n} className="border-t border-line/60 py-5 first:border-0">
            <div className="mb-3 flex items-baseline justify-between gap-4"><span className="flex min-w-0 items-center gap-3"><StatusMark status={i.status} /><span className="truncate font-semibold">{i.label}</span></span><span className="text-sm whitespace-nowrap text-soft">{i.status === "up" ? (i.uptime === null ? statusText.up : `${uptime(i.uptime)} available`) : statusText[i.status]}</span></div>
            <Days days={i.days} label={i.label} />
          </li>
        ))}
        {page.items.length === 0 && <li className="py-8 text-center text-soft">There is nothing on this page yet.</li>}
      </ul>
      <h2 className="mt-12 mb-4 text-xl">Outages in the last 14 days</h2>
      {page.incidents.length === 0 ? <p className="text-soft">No outages.</p> : (
        <ul className="panel px-4 sm:px-6">{page.incidents.map((i, n) => (
          <li key={n} className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 border-t border-line/60 py-3.5 first:border-0"><span className="font-semibold">{i.label}</span><span className="text-sm text-soft">{dateTime(i.startedAt)}, {i.endedAt ? `lasted ${duration(i.endedAt - i.startedAt)}` : "ongoing"}</span></li>
        ))}</ul>
      )}
      <p className="mt-12 text-sm text-faint">Updated at {clock(page.updatedAt)}. Powered by NodePulse.</p>
    </main>
  );
}
