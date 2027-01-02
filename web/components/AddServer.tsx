"use client";

import Link from "next/link";
import { useState } from "react";
import { api, type Server } from "@/lib/api";
import { useLive } from "@/lib/live";
import { Check, CopyBox, Dialog, Field, Form, StatusMark } from "./ui";

export function AddServer({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState("");
  const [made, setMade] = useState<{ server: Server; token: string } | null>(null);
  if (made) return <Dialog title={`Connect ${made.server.name}`} onClose={onClose}><Install id={made.server.id} token={made.token} onClose={onClose} /></Dialog>;
  return (
    <Dialog title="Add server" onClose={onClose}>
      <Form label="Continue" busyLabel="Adding…" onCancel={onClose} submit={async () => setMade(await api("POST", "/api/servers", { name }))}>
        <Field label="Name" hint="How it appears in the overview, for example Raspberry Pi at home."><input className="field" autoFocus required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} /></Field>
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
      <p className="text-soft">Run this command on the server you want to monitor. It works on Linux with systemd, including Raspberry Pi. The token is shown only now.</p>
      <CopyBox text={`curl -fsSL ${location.origin}/install.sh | sudo sh -s -- --server ${location.origin} --token ${token}${control ? " --docker-control" : ""}`} />
      {local && <p className="rounded-xl bg-warn/15 px-4 py-3">You opened the address {location.hostname}, which other computers cannot reach. Replace it in both places in the command with the IP address or domain of this server.</p>}
      <Check label="Allow control of Docker containers" hint="Containers can be started, stopped and restarted from the dashboard." checked={control} onChange={setControl} />
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-5">
        <p role="status" className="flex items-center gap-2.5"><StatusMark status={online ? "up" : "pending"} />{online ? "Connected, data is coming in" : "Waiting for the first data…"}</p>
        {online ? <Link className="btn btn-main" href={`/server?id=${id}`} onClick={onClose}>Open server</Link> : <button type="button" className="btn" onClick={onClose}>Close</button>}
      </div>
    </div>
  );
}
