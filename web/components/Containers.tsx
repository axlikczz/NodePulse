"use client";

import { useState } from "react";
import { api, type Container, type Server } from "@/lib/api";
import { bytes, percent } from "@/lib/format";
import { Confirm, StatusMark, useAction, useToast } from "./ui";

const states: Record<string, string> = { running: "Běží", exited: "Zastavený", created: "Vytvořený", paused: "Pozastavený", restarting: "Restartuje se", removing: "Odstraňuje se", dead: "Selhal" };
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
              <p className="truncate text-sm text-soft" title={c.image}>{c.image}{c.ports.length > 0 && <span className="text-faint"> (porty {c.ports.join(", ")})</span>}</p>
            </div>
            <p className="flex items-center gap-2 text-sm"><StatusMark status={mark(c)} />{c.health === "unhealthy" ? "Neprošel kontrolou" : states[c.state] ?? c.state}</p>
            <p className="text-sm max-lg:col-start-1"><span className="text-soft">CPU </span>{c.state === "running" ? percent(c.cpu) : "–"}<span className="ml-4 lg:hidden"><span className="text-soft">RAM </span>{c.state === "running" ? bytes(c.memUsed) : "–"}</span></p>
            <p className="text-sm max-lg:hidden"><span className="text-soft">RAM </span>{c.state === "running" ? bytes(c.memUsed) : "–"}</p>
            <div className="flex justify-end gap-1 max-lg:col-span-2 max-lg:justify-start">
              {control && !c.protected && (c.state === "running" ? <>
                <button className="btn btn-quiet lg:-my-1" disabled={busy === c.id} onClick={() => setAsk({ c, action: "restart" })} aria-label={`Restartovat ${c.name}`}>Restartovat</button>
                <button className="btn btn-quiet lg:-my-1" disabled={busy === c.id} onClick={() => setAsk({ c, action: "stop" })} aria-label={`Zastavit ${c.name}`}>Zastavit</button>
              </> : (
                <button className="btn lg:-my-1" disabled={busy === c.id} aria-label={`Spustit ${c.name}`} onClick={async () => { setBusy(c.id); await act(() => api("POST", url(c, "start")), `${c.name} je spuštěný`); setBusy(null); }}>{busy === c.id ? "Spouštím…" : "Spustit"}</button>
              ))}
              {control && c.protected && <span className="text-sm text-faint">Součást NodePulse</span>}
            </div>
          </li>
        ))}
      </ul>
      {ask && <Confirm
        title={`${ask.action === "stop" ? "Zastavit" : "Restartovat"} ${ask.c.name}?`}
        text={ask.action === "stop" ? "Služba přestane fungovat, dokud kontejner znovu nespustíte." : "Služba bude chvíli nedostupná."}
        label={ask.action === "stop" ? "Zastavit" : "Restartovat"} busyLabel={ask.action === "stop" ? "Zastavuji…" : "Restartuji…"} onClose={() => setAsk(null)}
        action={async () => { await api("POST", url(ask.c, ask.action)); toast(`${ask.c.name} je ${ask.action === "stop" ? "zastavený" : "restartovaný"}`); setAsk(null); }}
      />}
    </div>
  );
}
