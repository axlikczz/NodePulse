"use client";

import { useState } from "react";
import { api, type Container, type Server } from "@/lib/api";
import { bytes, percent } from "@/lib/format";
import { Confirm, StatusMark, useAction, useToast } from "./ui";

const states: Record<string, string> = { running: "Running", exited: "Stopped", created: "Created", paused: "Paused", restarting: "Restarting", removing: "Removing", dead: "Failed" };
const mark = (c: Container) => (c.health === "unhealthy" || c.state === "dead" ? "down" : c.state === "running" ? "up" : c.state === "restarting" ? "pending" : "paused");

export function ContainerList({ server, items }: { server: Server; items: Container[] }) {
  const [ask, setAsk] = useState<{ c: Container; action: "stop" | "restart" } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const act = useAction();
  const toast = useToast();
  const control = Boolean(server.host?.control) && server.status === "up";
  const url = (c: Container, a: string) => `/api/servers/${server.id}/containers/${c.id}/${a}`;
  return (
    <div className="panel px-4 sm:px-6">
      <ul>
        {items.map((c) => (
          <li key={c.id} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-6 gap-y-2 border-t border-line/60 py-3.5 first:border-0 lg:grid-cols-[minmax(0,1fr)_150px_80px_170px_200px]">
            <div className="min-w-0">
              <p className="truncate font-semibold" title={c.name}>{c.name}</p>
              <p className="truncate text-sm text-soft" title={c.image}>{c.image}{c.ports.length > 0 && <span className="text-faint"> (ports {c.ports.join(", ")})</span>}</p>
            </div>
            <p className="flex items-center gap-2 text-sm"><StatusMark status={mark(c)} />{c.health === "unhealthy" ? "Unhealthy" : states[c.state] ?? c.state}</p>
            <p className="text-sm max-lg:col-start-1"><span className="text-soft">CPU </span>{c.state === "running" ? percent(c.cpu) : "–"}<span className="ml-4 lg:hidden"><span className="text-soft">RAM </span>{c.state === "running" ? bytes(c.memUsed) : "–"}</span></p>
            <p className="text-sm max-lg:hidden"><span className="text-soft">RAM </span>{c.state === "running" ? bytes(c.memUsed) : "–"}</p>
            <div className="flex justify-end gap-1 max-lg:col-span-2 max-lg:justify-start">
              {control && !c.protected && (c.state === "running" ? <>
                <button className="btn btn-quiet lg:-my-1" disabled={busy === c.id} onClick={() => setAsk({ c, action: "restart" })} aria-label={`Restart ${c.name}`}>Restart</button>
                <button className="btn btn-quiet lg:-my-1" disabled={busy === c.id} onClick={() => setAsk({ c, action: "stop" })} aria-label={`Stop ${c.name}`}>Stop</button>
              </> : (
                <button className="btn lg:-my-1" disabled={busy === c.id} aria-label={`Start ${c.name}`} onClick={async () => { setBusy(c.id); await act(() => api("POST", url(c, "start")), `${c.name} started`); setBusy(null); }}>{busy === c.id ? "Starting…" : "Start"}</button>
              ))}
              {control && c.protected && <span className="text-sm text-faint">Part of NodePulse</span>}
            </div>
          </li>
        ))}
      </ul>
      {ask && <Confirm
        title={`${ask.action === "stop" ? "Stop" : "Restart"} ${ask.c.name}?`}
        text={ask.action === "stop" ? "The service stops working until you start the container again." : "The service will be unavailable for a moment."}
        label={ask.action === "stop" ? "Stop" : "Restart"} busyLabel={ask.action === "stop" ? "Stopping…" : "Restarting…"} onClose={() => setAsk(null)}
        action={async () => { await api("POST", url(ask.c, ask.action)); toast(`${ask.c.name} ${ask.action === "stop" ? "stopped" : "restarted"}`); setAsk(null); }}
      />}
    </div>
  );
}
