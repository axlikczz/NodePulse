"use client";

import Link from "next/link";
import { useState } from "react";
import { api, type Server } from "@/lib/api";
import { useLive } from "@/lib/live";
import { Check, CopyBox, Dialog, Field, Form, StatusMark } from "./ui";

export function AddServer({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState("");
  const [made, setMade] = useState<{ server: Server; token: string } | null>(null);
  if (made) return <Dialog title={`Připojte ${made.server.name}`} onClose={onClose}><Install id={made.server.id} token={made.token} onClose={onClose} /></Dialog>;
  return (
    <Dialog title="Přidat server" onClose={onClose}>
      <Form label="Pokračovat" busyLabel="Přidávám…" onCancel={onClose} submit={async () => setMade(await api("POST", "/api/servers", { name }))}>
        <Field label="Název" hint="Jak ho chcete vidět v přehledu, třeba Raspberry Pi doma."><input className="field" autoFocus required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} /></Field>
      </Form>
    </Dialog>
  );
}

export function Install({ id, token, onClose }: { id: string; token: string; onClose: () => void }) {
  const [control, setControl] = useState(false);
  const { servers } = useLive();
  const online = servers.find((s) => s.id === id)?.status === "up";
  const local = ["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);
  return (
    <div className="flex flex-col gap-5">
      <p className="text-soft">Spusťte tento příkaz na serveru, který chcete sledovat. Funguje na Linuxu se systemd včetně Raspberry Pi. Token vidíte jen teď.</p>
      <CopyBox text={`curl -fsSL ${location.origin}/install.sh | sudo sh -s -- --server ${location.origin} --token ${token}${control ? " --docker-control" : ""}`} />
      {local && <p className="rounded-xl bg-warn/15 px-4 py-3">Máte otevřenou adresu {location.hostname}, na kterou se jiný počítač nepřipojí. V příkazu ji na obou místech nahraďte IP adresou nebo doménou tohoto serveru.</p>}
      <Check label="Povolit ovládání Docker kontejnerů" hint="Z dashboardu půjde kontejnery spouštět, zastavovat a restartovat." checked={control} onChange={setControl} />
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-5">
        <p role="status" className="flex items-center gap-2.5"><StatusMark status={online ? "up" : "pending"} />{online ? "Připojeno, data už chodí" : "Čekám na první data…"}</p>
        {online ? <Link className="btn btn-main" href={`/server?id=${id}`} onClick={onClose}>Otevřít server</Link> : <button type="button" className="btn" onClick={onClose}>Zavřít</button>}
      </div>
    </div>
  );
}
