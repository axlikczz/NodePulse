"use client";

import { useState } from "react";
import { api, type Monitor, type MonitorKind } from "@/lib/api";
import { Dialog, Field, Form, Segmented, useToast } from "./ui";

const blank = { name: "", kind: "http" as MonitorKind, target: "", interval: 60, timeout: 10, retries: 2, expected: "200-299", keyword: "", certDays: 14 };
const targets: Record<MonitorKind, [string, string, string]> = {
  http: ["Adresa", "https://example.com", "U adres s https:// se hlídá i platnost certifikátu."],
  tls: ["Doména", "example.com", "Bez https://. Jiný port než 443 připište za dvojtečku."],
  minecraft: ["Adresa serveru", "mc.example.com", "Java Edition. Jiný port než 25565 připište za dvojtečku."],
};
const intervals: [number, string][] = [[20, "20 sekund"], [30, "30 sekund"], [60, "1 minutu"], [300, "5 minut"], [900, "15 minut"], [3600, "1 hodinu"], [21600, "6 hodin"], [86400, "24 hodin"]];

export function MonitorForm({ monitor, onClose }: { monitor?: Monitor; onClose: () => void }) {
  const [v, setV] = useState(monitor ? { ...blank, ...monitor, expected: monitor.expected || "200-299" } : blank);
  const toast = useToast();
  const set = (p: Partial<typeof blank>) => setV((o) => ({ ...o, ...p }));
  const [label, placeholder, hint] = targets[v.kind];
  const options = intervals.some(([s]) => s === v.interval) ? intervals : [...intervals, [v.interval, `${v.interval} sekund`] as [number, string]];
  return (
    <Dialog title={monitor ? "Upravit monitor" : "Přidat monitor"} onClose={onClose}>
      <Form
        label={monitor ? "Uložit změny" : "Přidat monitor"} busyLabel="Ukládám…" onCancel={onClose}
        submit={async () => {
          const { name, kind, target, interval, timeout, retries, expected, keyword, certDays } = v;
          await api(monitor ? "PUT" : "POST", monitor ? `/api/monitors/${monitor.id}` : "/api/monitors", { name, kind, target, interval, timeout, retries, expected, keyword, certDays });
          toast(monitor ? "Změny jsou uložené" : "Monitor je přidaný"); onClose();
        }}
      >
        <div><Segmented<MonitorKind> label="Co sledovat" value={v.kind} onChange={(kind) => set({ kind })} options={[["http", "Web nebo API"], ["tls", "Certifikát"], ["minecraft", "Minecraft"]]} /></div>
        <Field label={label} hint={hint}><input className="field" autoFocus required inputMode="url" autoCapitalize="none" spellCheck={false} placeholder={placeholder} value={v.target} onChange={(e) => set({ target: e.target.value })} /></Field>
        <Field label="Název"><input className="field" required maxLength={80} value={v.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label="Kontrolovat každých"><select className="field" value={v.interval} onChange={(e) => set({ interval: Number(e.target.value) })}>{options.map(([s, t]) => <option key={s} value={s}>{t}</option>)}</select></Field>
          <Field label="Hlásit výpadek"><select className="field" value={v.retries} onChange={(e) => set({ retries: Number(e.target.value) })}>
            {[0, 1, 2, 3, 5, 10].concat([0, 1, 2, 3, 5, 10].includes(v.retries) ? [] : [v.retries]).map((n) => <option key={n} value={n}>{n === 0 ? "hned po první chybě" : `po ${n + 1} chybách za sebou`}</option>)}
          </select></Field>
        </div>
        <details className="group">
          <summary className="font-medium text-soft hover:text-ink">Další nastavení</summary>
          <div className="mt-4 grid gap-5 sm:grid-cols-2">
            <Field label="Časový limit (s)"><input className="field" type="number" min={1} max={60} required value={v.timeout} onChange={(e) => set({ timeout: Number(e.target.value) })} /></Field>
            {v.kind !== "minecraft" && <Field label="Upozornit na certifikát (dní předem)"><input className="field" type="number" min={0} max={365} required value={v.certDays} onChange={(e) => set({ certDays: Number(e.target.value) })} /></Field>}
            {v.kind === "http" && <>
              <Field label="Povolené stavové kódy" hint="Třeba 200-299 nebo 200,401."><input className="field" value={v.expected} onChange={(e) => set({ expected: e.target.value })} /></Field>
              <Field label="Text, který má stránka obsahovat" hint="Nepovinné, záleží na velikosti písmen."><input className="field" value={v.keyword} onChange={(e) => set({ keyword: e.target.value })} /></Field>
            </>}
          </div>
        </details>
      </Form>
    </Dialog>
  );
}
