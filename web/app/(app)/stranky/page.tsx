"use client";

import { useCallback, useEffect, useState } from "react";
import { Confirm, Dialog, Empty, Field, Form, PageHead, useToast } from "@/components/ui";
import { api, type StatusItem, type StatusPage } from "@/lib/api";
import { plural, slugify } from "@/lib/format";
import { useLive } from "@/lib/live";

export default function Pages() {
  const [pages, setPages] = useState<StatusPage[] | null>(null);
  const [edit, setEdit] = useState<StatusPage | "new" | null>(null);
  const [remove, setRemove] = useState<StatusPage | null>(null);
  const toast = useToast();
  const load = useCallback(() => api<StatusPage[]>("GET", "/api/pages").then(setPages).catch(() => {}), []);
  useEffect(() => { load(); }, [load]);
  const button = <button className="btn btn-main" onClick={() => setEdit("new")}>Vytvořit stránku</button>;
  return (
    <>
      <PageHead title="Status stránky" lead="Veřejný přehled pro zákazníky nebo komunitu. Ukazuje jen názvy, stav a dostupnost, nikdy adresy ani chyby.">{pages && pages.length > 0 && button}</PageHead>
      {pages?.length === 0 && <Empty title="Ukažte ostatním, že vše běží" text="Vyberte servery a weby, dejte jim srozumitelné názvy a pošlete odkaz.">{button}</Empty>}
      {pages && pages.length > 0 && (
        <ul className="panel px-4 sm:px-6">
          {pages.map((p) => (
            <li key={p.id} className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border-t border-line/60 py-4 first:border-0">
              <div className="min-w-0"><p className="font-semibold">{p.title}</p><p className="text-sm text-soft">/s/{p.slug}, {plural(p.items.length, "položka", "položky", "položek")}</p></div>
              <div className="flex flex-wrap gap-1 max-sm:-ml-3">
                <a className="btn max-sm:ml-3" href={`/s/${p.slug}`} target="_blank" rel="noreferrer">Otevřít</a>
                <button className="btn btn-quiet" onClick={() => setEdit(p)}>Upravit</button>
                <button className="btn btn-quiet" onClick={() => setRemove(p)}>Smazat</button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {edit && <PageForm page={edit === "new" ? undefined : edit} onClose={() => setEdit(null)} onSaved={load} />}
      {remove && <Confirm title={`Smazat ${remove.title}?`} text="Odkaz přestane fungovat. Sledování serverů a webů poběží dál." label="Smazat stránku" busyLabel="Mažu…" onClose={() => setRemove(null)}
        action={async () => { await api("DELETE", `/api/pages/${remove.id}`); await load(); toast("Stránka je smazaná"); setRemove(null); }} />}
    </>
  );
}

function PageForm({ page, onClose, onSaved }: { page?: StatusPage; onClose: () => void; onSaved: () => Promise<unknown> }) {
  const { servers, monitors } = useLive();
  const [title, setTitle] = useState(page?.title ?? "");
  const [slug, setSlug] = useState(page?.slug ?? "");
  const [touched, setTouched] = useState(Boolean(page));
  const [description, setDescription] = useState(page?.description ?? "");
  const [items, setItems] = useState<StatusItem[]>(page?.items ?? []);
  const toast = useToast();
  const all: StatusItem[] = [...servers.map((s) => ({ kind: "server" as const, id: s.id, label: s.name })), ...monitors.map((m) => ({ kind: "monitor" as const, id: m.id, label: m.name }))];
  const rest = all.filter((a) => !items.some((i) => i.id === a.id));
  const move = (i: number, by: number) => setItems((l) => { const n = [...l]; [n[i], n[i + by]] = [n[i + by]!, n[i]!]; return n; });
  return (
    <Dialog title={page ? "Upravit status stránku" : "Nová status stránka"} onClose={onClose}>
      <Form label={page ? "Uložit změny" : "Vytvořit stránku"} busyLabel="Ukládám…" onCancel={onClose} submit={async () => {
        await api(page ? "PUT" : "POST", page ? `/api/pages/${page.id}` : "/api/pages", { title, slug, description, items });
        await onSaved(); toast(page ? "Změny jsou uložené" : "Stránka je vytvořená"); onClose();
      }}>
        <Field label="Nadpis"><input className="field" autoFocus required maxLength={80} placeholder="Stav našich služeb" value={title} onChange={(e) => { setTitle(e.target.value); if (!touched) setSlug(slugify(e.target.value)); }} /></Field>
        <Field label="Adresa" hint={`${location.origin}/s/${slug || "…"}`}><input className="field" required maxLength={60} autoCapitalize="none" spellCheck={false} value={slug} onChange={(e) => { setTouched(true); setSlug(e.target.value.toLowerCase()); }} /></Field>
        <Field label="Popis (nepovinný)"><textarea className="field" rows={2} maxLength={500} value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
        <fieldset>
          <legend className="mb-1.5 font-medium">Co na stránce bude</legend>
          <ul className="flex flex-col gap-2">
            {items.map((it, i) => (
              <li key={it.id} className="flex items-center gap-1 max-sm:flex-wrap max-sm:justify-end">
                <input className="field max-sm:basis-full" aria-label="Veřejný název" required maxLength={80} value={it.label} onChange={(e) => setItems((l) => l.map((x) => (x.id === it.id ? { ...x, label: e.target.value } : x)))} />
                <Arrow label={`Posunout ${it.label} nahoru`} disabled={i === 0} onClick={() => move(i, -1)} d="m2 7 5-5 5 5" />
                <Arrow label={`Posunout ${it.label} dolů`} disabled={i === items.length - 1} onClick={() => move(i, 1)} d="m2 2 5 5 5-5" />
                <button type="button" className="btn btn-quiet" aria-label={`Odebrat ${it.label}`} onClick={() => setItems((l) => l.filter((x) => x.id !== it.id))}>Odebrat</button>
              </li>
            ))}
          </ul>
          {items.length === 0 && <p className="text-sm text-soft">Zatím nic. Vyberte ze seznamu.</p>}
          {rest.length > 0 && (
            <select className="field mt-3" aria-label="Přidat na stránku" value="" onChange={(e) => { const a = all.find((x) => x.id === e.target.value); if (a) setItems((l) => [...l, a]); }}>
              <option value="">Přidat server nebo web…</option>
              {rest.map((a) => <option key={a.id} value={a.id}>{a.label}</option>)}
            </select>
          )}
          {all.length === 0 && <p className="text-sm text-soft">Nejdřív přidejte nějaký server nebo monitor.</p>}
        </fieldset>
      </Form>
    </Dialog>
  );
}

function Arrow({ label, d, ...p }: { label: string; d: string; disabled: boolean; onClick: () => void }) {
  return <button type="button" className="btn btn-quiet w-9 shrink-0 px-0" aria-label={label} {...p}><svg width="14" height="9" viewBox="0 0 14 9" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d={d} /></svg></button>;
}
