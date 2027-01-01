"use client";

import { downloadIncidents } from "@/lib/export";

import { useCallback, useEffect, useState } from "react";
import { Incidents } from "@/components/Incidents";
import { Check, Confirm, Dialog, Empty, Field, Form, PageHead, Segmented, StatusMark, useAction, useToast } from "@/components/ui";
import { api, type Channel } from "@/lib/api";
import { dateTime } from "@/lib/format";
import { useLive } from "@/lib/live";

export default function Alerts() {
  const { incidents, subscribe } = useLive();
  const [channels, setChannels] = useState<Channel[] | null>(null);
  const [edit, setEdit] = useState<Channel | "new" | null>(null);
  const [remove, setRemove] = useState<Channel | null>(null);
  const [testing, setTesting] = useState("");
  const act = useAction();
  const toast = useToast();
  const load = useCallback(() => { api<Channel[]>("GET", "/api/channels").then(setChannels).catch(() => {}); }, []);
  useEffect(() => { load(); return subscribe((e) => { if (e.type === "channels" || e.type === "open") load(); }); }, [load, subscribe]);
  const button = <button className="btn btn-main" onClick={() => setEdit("new")}>Přidat kanál</button>;
  return (
    <>
      <PageHead title="Upozornění" lead="Zpráva přijde při výpadku, po obnovení a před koncem platnosti certifikátu.">{channels && channels.length > 0 && button}</PageHead>
      {channels?.length === 0 && <Empty title="Nikam zatím nepíšu" text="Připojte Discord nebo Telegram a o výpadku se dozvíte hned.">{button}</Empty>}
      {channels && channels.length > 0 && (
        <ul className="panel px-4 sm:px-6">
          {channels.map((c) => (
            <li key={c.id} className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border-t border-line/60 py-4 first:border-0">
              <div className="flex min-w-0 gap-3">
                <span className="pt-1"><StatusMark status={!c.enabled ? "paused" : c.lastError ? "down" : c.lastSent ? "up" : "pending"} /></span>
                <div className="min-w-0">
                  <p className="font-semibold">{c.name}</p>
                  <p className="text-sm break-words text-soft">{c.kind === "discord" ? "Discord" : `Telegram, chat ${c.chatId}`}. {!c.enabled ? "Vypnuto." : c.lastError ? `Poslední zpráva neodešla: ${c.lastError}.` : c.lastSent ? `Poslední zpráva odešla ${dateTime(c.lastSent)}.` : "Zatím nic neposláno."}</p>
                </div>
              </div>
              <div className="flex flex-wrap gap-1 max-sm:pl-3.5">
                <button className="btn" disabled={testing === c.id} onClick={async () => { setTesting(c.id); await act(() => api("POST", `/api/channels/${c.id}/test`), "Zkušební zpráva odešla"); setTesting(""); }}>{testing === c.id ? "Posílám…" : "Poslat zkoušku"}</button>
                <button className="btn btn-quiet" onClick={() => setEdit(c)}>Upravit</button>
                <button className="btn btn-quiet" onClick={() => setRemove(c)}>Smazat</button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <section className="mt-12">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-xl">Výpadky za 90 dní</h2>
          {!!incidents.length && <button className="btn" onClick={() => downloadIncidents(incidents)}>Stáhnout CSV</button>}
        </div>
        {incidents.length ? <Incidents items={incidents} /> : <p className="text-soft">Žádný výpadek. Až nějaký nastane, najdete tu jeho příčinu a délku.</p>}
      </section>
      {edit && <ChannelForm channel={edit === "new" ? undefined : edit} onClose={() => setEdit(null)} />}
      {remove && <Confirm title={`Smazat ${remove.name}?`} text="Na tento kanál už nebudou chodit žádná upozornění." label="Smazat kanál" busyLabel="Mažu…" onClose={() => setRemove(null)}
        action={async () => { await api("DELETE", `/api/channels/${remove.id}`); toast("Kanál je smazaný"); setRemove(null); }} />}
    </>
  );
}

function ChannelForm({ channel, onClose }: { channel?: Channel; onClose: () => void }) {
  const [kind, setKind] = useState<Channel["kind"]>(channel?.kind ?? "discord");
  const [name, setName] = useState(channel?.name ?? "");
  const [secret, setSecret] = useState("");
  const [chatId, setChatId] = useState(channel?.chatId ?? "");
  const [enabled, setEnabled] = useState(channel?.enabled ?? true);
  const toast = useToast();
  const keep = channel ? "Uloženou hodnotu nezobrazuji. Vyplňte, jen když ji chcete změnit." : null;
  return (
    <Dialog title={channel ? "Upravit kanál" : "Přidat kanál"} onClose={onClose}>
      <Form label={channel ? "Uložit změny" : "Přidat kanál"} busyLabel="Ukládám…" onCancel={onClose} submit={async () => {
        await api(channel ? "PUT" : "POST", channel ? `/api/channels/${channel.id}` : "/api/channels", { name, kind, secret, chatId, enabled });
        toast(channel ? "Změny jsou uložené" : "Kanál je přidaný, pošlete si zkoušku"); onClose();
      }}>
        {!channel && <div><Segmented label="Služba" value={kind} onChange={setKind} options={[["discord", "Discord"], ["telegram", "Telegram"]]} /></div>}
        <Field label="Název"><input className="field" autoFocus required maxLength={80} placeholder="Třeba Provoz" value={name} onChange={(e) => setName(e.target.value)} /></Field>
        {kind === "discord"
          ? <Field label="Adresa webhooku" hint={keep ?? "V Discordu: Nastavení kanálu, Integrace, Webhooky, Kopírovat URL."}><input className="field" type="password" autoComplete="off" required={!channel} placeholder="https://discord.com/api/webhooks/…" value={secret} onChange={(e) => setSecret(e.target.value)} /></Field>
          : <>
            <Field label="Token bota" hint={keep ?? "Dostanete ho od @BotFather příkazem /newbot."}><input className="field" type="password" autoComplete="off" required={!channel} value={secret} onChange={(e) => setSecret(e.target.value)} /></Field>
            <Field label="ID chatu" hint="Napište botovi a své ID zjistěte třeba u @userinfobot. ID skupin začínají pomlčkou."><input className="field" required value={chatId} onChange={(e) => setChatId(e.target.value)} /></Field>
          </>}
        <Check label="Posílat upozornění" checked={enabled} onChange={setEnabled} />
      </Form>
    </Dialog>
  );
}
