"use client";

import { useState } from "react";
import { api, type Monitor, type MonitorKind } from "@/lib/api";
import { Dialog, Field, Form, Segmented, useToast } from "./ui";

const blank = { name: "", kind: "http" as MonitorKind, target: "", interval: 60, timeout: 10, retries: 2, expected: "200-299", keyword: "", certDays: 14 };
const targets: Record<MonitorKind, [string, string, string]> = {
  http: ["Address", "https://example.com", "For https:// addresses the certificate expiry is watched too."],
  tls: ["Domain", "example.com", "Without https://. Add a port other than 443 after a colon."],
  minecraft: ["Server address", "mc.example.com", "Java Edition. Add a port other than 25565 after a colon."],
};
const intervals: [number, string][] = [[20, "20 seconds"], [30, "30 seconds"], [60, "1 minute"], [300, "5 minutes"], [900, "15 minutes"], [3600, "1 hour"], [21600, "6 hours"], [86400, "24 hours"]];

export function MonitorForm({ monitor, onClose }: { monitor?: Monitor; onClose: () => void }) {
  const [v, setV] = useState(monitor ? { ...blank, ...monitor, expected: monitor.expected || "200-299" } : blank);
  const toast = useToast();
  const set = (p: Partial<typeof blank>) => setV((o) => ({ ...o, ...p }));
  const [label, placeholder, hint] = targets[v.kind];
  const options = intervals.some(([s]) => s === v.interval) ? intervals : [...intervals, [v.interval, `${v.interval} seconds`] as [number, string]];
  return (
    <Dialog title={monitor ? "Edit monitor" : "Add monitor"} onClose={onClose}>
      <Form
        label={monitor ? "Save changes" : "Add monitor"} busyLabel="Saving…" onCancel={onClose}
        submit={async () => {
          const { name, kind, target, interval, timeout, retries, expected, keyword, certDays } = v;
          await api(monitor ? "PUT" : "POST", monitor ? `/api/monitors/${monitor.id}` : "/api/monitors", { name, kind, target, interval, timeout, retries, expected, keyword, certDays });
          toast(monitor ? "Changes saved" : "Monitor added"); onClose();
        }}
      >
        <div><Segmented<MonitorKind> label="What to monitor" value={v.kind} onChange={(kind) => set({ kind })} options={[["http", "Website or API"], ["tls", "Certificate"], ["minecraft", "Minecraft"]]} /></div>
        <Field label={label} hint={hint}><input className="field" autoFocus required inputMode="url" autoCapitalize="none" spellCheck={false} placeholder={placeholder} value={v.target} onChange={(e) => set({ target: e.target.value })} /></Field>
        <Field label="Name"><input className="field" required maxLength={80} value={v.name} onChange={(e) => set({ name: e.target.value })} /></Field>
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label="Check every"><select className="field" value={v.interval} onChange={(e) => set({ interval: Number(e.target.value) })}>{options.map(([s, t]) => <option key={s} value={s}>{t}</option>)}</select></Field>
          <Field label="Report an outage"><select className="field" value={v.retries} onChange={(e) => set({ retries: Number(e.target.value) })}>
            {[0, 1, 2, 3, 5, 10].concat([0, 1, 2, 3, 5, 10].includes(v.retries) ? [] : [v.retries]).map((n) => <option key={n} value={n}>{n === 0 ? "right after the first failure" : `after ${n + 1} failures in a row`}</option>)}
          </select></Field>
        </div>
        <details className="group">
          <summary className="font-medium text-soft hover:text-ink">More settings</summary>
          <div className="mt-4 grid gap-5 sm:grid-cols-2">
            <Field label="Timeout (s)"><input className="field" type="number" min={1} max={60} required value={v.timeout} onChange={(e) => set({ timeout: Number(e.target.value) })} /></Field>
            {v.kind !== "minecraft" && <Field label="Certificate warning (days ahead)"><input className="field" type="number" min={0} max={365} required value={v.certDays} onChange={(e) => set({ certDays: Number(e.target.value) })} /></Field>}
            {v.kind === "http" && <>
              <Field label="Allowed status codes" hint="For example 200-299 or 200,401."><input className="field" value={v.expected} onChange={(e) => set({ expected: e.target.value })} /></Field>
              <Field label="Text the page must contain" hint="Optional, case sensitive."><input className="field" value={v.keyword} onChange={(e) => set({ keyword: e.target.value })} /></Field>
            </>}
          </div>
        </details>
      </Form>
    </Dialog>
  );
}
