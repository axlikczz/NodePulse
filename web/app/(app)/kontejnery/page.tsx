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
      <PageHead title="Kontejnery" lead={all.length ? `Běží ${all.filter((c) => c.state === "running").length} z ${plural(all.length, "kontejneru", "kontejnerů", "kontejnerů")}.` : undefined} />
      {all.length === 0 ? <Empty title="Žádné kontejnery" text="Objeví se tu samy, jakmile agent najde na některém serveru Docker." /> : <>
        <input type="search" className="field mb-8 max-w-sm" placeholder="Hledat podle názvu nebo obrazu" aria-label="Hledat kontejner" value={q} onChange={(e) => setQ(e.target.value)} />
        <div className="flex flex-col gap-10">
          {groups.map(({ s, items }) => (
            <section key={s.id}>
              <h2 className="mb-1 flex items-center gap-2.5 text-xl"><StatusMark status={serverStatus(s)} label={serverText(s)} /><Link className="hover:underline" href={`/server?id=${s.id}`}>{s.name}</Link></h2>
              <p className="mb-4 text-soft">{s.status === "down" ? "Server neodpovídá, tohle je poslední známý stav." : s.host?.control ? "Ovládání je povolené." : "Jen pro čtení. Ovládání povolíte v nastavení agenta proměnnou NODEPULSE_DOCKER_CONTROL=true."}</p>
              <ContainerList server={s} items={items} />
            </section>
          ))}
          {groups.length === 0 && <p className="text-soft">Hledání „{q}“ nic nenašlo.</p>}
        </div>
      </>}
    </>
  );
}
