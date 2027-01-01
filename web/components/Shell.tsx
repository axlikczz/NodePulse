"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { api, SIGNED_OUT, message, type Session } from "@/lib/api";
import { LiveProvider, useLive } from "@/lib/live";
import { NavPill } from "./motion";
import { PixelHorizon } from "./PixelHorizon";
import { Dialog, Field, Form, ToastProvider, useToast, useTitle } from "./ui";

const nav: [string, string, string[], React.ReactNode][] = [
  ["/", "Přehled", ["/server"], <path key="i" d="M2 10h3l2.5-6 4 12 2.5-6h4" />],
  ["/kontejnery", "Kontejnery", [], <path key="i" d="M10 2.5 17 6v8l-7 3.5L3 14V6Zm0 0V10m0 0 7-4m-7 4L3 6m7 4v7.5" />],
  ["/monitory", "Monitory", ["/monitor"], <path key="i" d="M10 2.5a7.5 7.5 0 1 0 0 15 7.5 7.5 0 0 0 0-15Zm0 0c-4 4-4 11 0 15m0-15c4 4 4 11 0 15M3 10h14" />],
  ["/upozorneni", "Upozornění", [], <path key="i" d="M5 8.5a5 5 0 0 1 10 0c0 4 1.5 5 1.5 5h-13S5 12.5 5 8.5ZM8.5 16.5a1.8 1.8 0 0 0 3 0" />],
  ["/stranky", "Status stránky", [], <path key="i" d="M3 4h14v12H3Zm0 4h14M6.5 12.5l2 1.5 4.5-3.5" />],
];

export function Logo() {
  return (
    <span className="inline-flex items-center gap-2.5 text-lg font-semibold tracking-tight">
      <svg width="28" height="28" viewBox="0 0 32 32" className="logo" aria-hidden><rect width="32" height="32" rx="9" fill="#3563f0" /><path pathLength="1" d="M5 17h5l3.5-8 5 14 3-6H27" fill="none" stroke="#fff" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" /></svg>
      NodePulse
    </span>
  );
}

export function App({ children }: { children: React.ReactNode }) {
  const [session, setSession] = useState<Session | null>(null);
  const [error, setError] = useState("");
  const load = () => api<Session>("GET", "/api/session").then((s) => { setSession(s); setError(""); }).catch((e) => setError(message(e)));
  useEffect(() => {
    load();
    const out = () => setSession((s) => s && { ...s, user: null });
    window.addEventListener(SIGNED_OUT, out);
    return () => window.removeEventListener(SIGNED_OUT, out);
  }, []);

  if (error && !session) return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-4 px-5"><Logo /><p role="alert">{error}</p><p><button className="btn" onClick={load}>Zkusit znovu</button></p></main>
  );
  if (!session) return <main className="grid min-h-dvh place-items-center" aria-busy="true"><Logo /></main>;
  if (!session.user) return <SignIn first={session.setupRequired} onDone={(user) => setSession({ ...session, setupRequired: false, user })} />;
  return <ToastProvider><LiveProvider><Shell session={session} onSignOut={() => setSession({ ...session, user: null })}>{children}</Shell></LiveProvider></ToastProvider>;
}

function SignIn({ first, onDone }: { first: boolean; onDone: (u: NonNullable<Session["user"]>) => void }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  useTitle(first ? "První spuštění" : "Přihlášení");
  return (
    <div className="relative isolate overflow-hidden"><PixelHorizon className="absolute inset-x-0 bottom-0 -z-10 h-[62dvh] w-full" /><main className="page mx-auto flex min-h-dvh w-full max-w-[460px] flex-col justify-center px-5 py-10"><div className="panel rounded-[20px] bg-panel p-6 shadow-[inset_0_0_0_1px_#ffffff12] sm:p-9">
      <Logo />
      <h1 className="mt-10 text-4xl">{first ? "Vytvořte účet správce" : "Přihlaste se"}</h1>
      <p className="mt-3 mb-8 text-soft">{first ? "Tímto účtem se budete přihlašovat do dashboardu. Další krok už je váš první server." : "Pokračujte ke svým serverům a webům."}</p>
      <Form
        label={first ? "Vytvořit účet" : "Přihlásit se"} busyLabel={first ? "Vytvářím účet…" : "Přihlašuji…"}
        submit={async () => onDone((await api<{ user: NonNullable<Session["user"]> }>("POST", first ? "/api/setup" : "/api/login", { username, password })).user)}
      >
        <Field label="Uživatelské jméno"><input className="field" autoFocus required maxLength={64} autoComplete="username" autoCapitalize="none" value={username} onChange={(e) => setUsername(e.target.value)} /></Field>
        <Field label="Heslo" hint={first ? "Alespoň 10 znaků." : undefined}><input className="field" type="password" required minLength={first ? 10 : undefined} autoComplete={first ? "new-password" : "current-password"} value={password} onChange={(e) => setPassword(e.target.value)} /></Field>
      </Form>
    </div></main></div>
  );
}

function Shell({ session, onSignOut, children }: { session: Session; onSignOut: () => void; children: React.ReactNode }) {
  const path = usePathname().replace(/\/$/, "") || "/";
  const { ready, connected } = useLive();
  const [account, setAccount] = useState(false);
  const link = ([href, label, also, icon]: (typeof nav)[number], mobile: boolean) => {
    const active = path === href || also.includes(path);
    return (
      <Link key={href} href={href} aria-current={active ? "page" : undefined}
        className={mobile ? `flex min-h-14 flex-1 flex-col items-center justify-center gap-1 text-[11px] font-medium ${active ? "text-ink" : "text-soft"}` : `flex items-center gap-2 rounded-lg px-2.5 py-2 font-semibold whitespace-nowrap transition-colors ${active ? "text-ink" : "text-soft hover:text-ink"}`}>
        <svg width="22" height="22" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" className={active ? "text-iris" : ""} aria-hidden>{icon}</svg>
        {mobile && href === "/stranky" ? "Stránky" : label}
      </Link>
    );
  };
  return (
    <div className="relative isolate mx-auto max-w-[1280px] px-4 pb-28 sm:px-6 lg:px-10 lg:pb-16">
      <header className="topbar flex items-center justify-between gap-3 py-4 xl:gap-7">
        <Link href="/" aria-label="NodePulse, přehled"><Logo /></Link>
        <nav aria-label="Hlavní" className="relative isolate flex flex-1 gap-1 max-lg:hidden"><NavPill path={path} />{nav.map((n) => link(n, false))}</nav>
        {connected && <span className="live-tag hidden items-center gap-2 text-sm sm:flex"><i />Živě</span>}
        <button className="btn btn-quiet -mr-3 min-w-0" onClick={() => setAccount(true)}>
          <svg width="19" height="19" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden><circle cx="10" cy="6" r="3.5"/><path d="M3 18v-2a7 5 0 0 1 14 0v2"/></svg>
          <span className="max-w-28 truncate">{session.user?.username}</span>
        </button>
      </header>
      {!connected && <p role="status" className="mb-4 rounded-xl bg-warn px-4 py-2.5 font-medium text-[#2b1d00]">Spojení s NodePulse se přerušilo. Data teď nejsou aktuální, připojuji se znovu.</p>}
      <main className="pt-5 lg:pt-9">{ready ? <div key={path} className="page">{children}</div> : <p className="py-20 text-center text-soft" aria-busy="true">{connected ? "Načítám…" : ""}</p>}</main>
      <nav aria-label="Hlavní" className="fixed inset-x-0 bottom-0 z-40 flex border-t border-line bg-panel pb-[env(safe-area-inset-bottom)] lg:hidden">{nav.map((n) => link(n, true))}</nav>
      {account && <Account session={session} onClose={() => setAccount(false)} onSignOut={onSignOut} />}
    </div>
  );
}

function Account({ session, onClose, onSignOut }: { session: Session; onClose: () => void; onSignOut: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const toast = useToast();
  return (
    <Dialog title={session.user?.username ?? ""} onClose={onClose}>
      <Form label="Změnit heslo" busyLabel="Měním heslo…" submit={async () => { await api("POST", "/api/password", { current, next }); toast("Heslo je změněné, ostatní zařízení jsou odhlášená"); onClose(); }}>
        <input type="text" hidden readOnly autoComplete="username" value={session.user?.username ?? ""} />
        <Field label="Současné heslo"><input className="field" type="password" required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} /></Field>
        <Field label="Nové heslo" hint="Alespoň 10 znaků."><input className="field" type="password" required minLength={10} autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} /></Field>
      </Form>
      <div className="mt-6 flex items-center justify-between border-t border-line pt-5 text-sm text-soft">
        <span>Verze {session.version}</span>
        <button className="btn" onClick={async () => { await api("POST", "/api/logout").catch(() => {}); onSignOut(); }}>Odhlásit se</button>
      </div>
    </Dialog>
  );
}
