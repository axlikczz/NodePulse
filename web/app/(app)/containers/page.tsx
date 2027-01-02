"use client";

import Link from "next/link";
import { useState } from "react";
import { ContainerList } from "@/components/Containers";
import { Empty, PageHead, StatusMark } from "@/components/ui";
import { plural, serverStatus, serverText } from "@/lib/format";
import { useLive } from "@/lib/live";

export default function Containers() {
  const { servers, containers } = useLive();
  const [q, setQ] = useState("");
  const all = Object.values(containers).flat();
  const match = (s: string) => s.toLowerCase().includes(q.trim().toLowerCase());
  const groups = servers.map((s) => ({ s, items: (containers[s.id] ?? []).filter((c) => match(c.name) || match(c.image)) })).filter((g) => g.items.length > 0);
  return (
    <>
      <PageHead title="Containers" lead={all.length ? `${all.filter((c) => c.state === "running").length} of ${plural(all.length, "container", "containers")} running.` : undefined} />
      {all.length === 0 ? <Empty title="No containers" text="They appear here on their own once an agent finds Docker on a server." /> : <>
        <input type="search" className="field mb-8 max-w-sm" placeholder="Search by name or image" aria-label="Search containers" value={q} onChange={(e) => setQ(e.target.value)} />
        <div className="flex flex-col gap-10">
          {groups.map(({ s, items }) => (
            <section key={s.id}>
              <h2 className="mb-1 flex items-center gap-2.5 text-xl"><StatusMark status={serverStatus(s)} label={serverText(s)} /><Link className="hover:underline" href={`/server?id=${s.id}`}>{s.name}</Link></h2>
              <p className="mb-4 text-soft">{s.status === "down" ? "The server is not responding, this is the last known state." : s.host?.control ? "Control is enabled." : "Read only. Enable control in the agent settings with NODEPULSE_DOCKER_CONTROL=true."}</p>
              <ContainerList server={s} items={items} />
            </section>
          ))}
          {groups.length === 0 && <p className="text-soft">No results for “{q}”.</p>}
        </div>
      </>}
    </>
  );
}
