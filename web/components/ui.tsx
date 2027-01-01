"use client";

import { createContext, useCallback, useContext, useEffect, useId, useRef, useState } from "react";
import { ApiError, message, type Status } from "@/lib/api";
import { statusText } from "@/lib/format";

/** State is told by shape and text as well as by colour. */
export function StatusMark({ status, size = 14, label = statusText[status] }: { status: Status; size?: number; label?: string }) {
  const shape = {
    up: <circle cx="7" cy="7" r="5" className="fill-good" />,
    warn: <path d="M7 1.5 13 12.5H1Z" className="fill-warn stroke-warn" strokeWidth="1" strokeLinejoin="round" />,
    down: <path d="m3 3 8 8m0-8-8 8" className="stroke-bad" strokeWidth="3" strokeLinecap="round" />,
    paused: <path d="M4.5 3v8m5-8v8" className="stroke-faint" strokeWidth="2.5" strokeLinecap="round" />,
    pending: <circle cx="7" cy="7" r="4.5" className="fill-none stroke-faint" strokeWidth="2" strokeDasharray="3 2.6" />,
  }[status];
  return <svg width={size} height={size} viewBox="0 0 14 14" role="img" aria-label={label} className="shrink-0 overflow-visible">{shape}</svg>;
}

export function PageHead({ title, children, lead }: { title: string; lead?: React.ReactNode; children?: React.ReactNode }) {
  useTitle(title);
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
      <div className="min-w-0">
        <h1 className="text-[clamp(1.75rem,1.2rem+2vw,2.6rem)] break-words">{title}</h1>
        {lead && <p className="mt-2 max-w-[65ch] text-soft">{lead}</p>}
      </div>
      {children && <div className="flex flex-wrap gap-2">{children}</div>}
    </header>
  );
}

export function useTitle(title: string) {
  useEffect(() => { document.title = title === "NodePulse" ? title : `${title} – NodePulse`; }, [title]);
}

export function Segmented<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: [T, string][]; onChange: (v: T) => void }) {
  return (
    <div role="radiogroup" aria-label={label} className="inline-flex rounded-[11px] bg-panel p-1">
      {options.map(([v, text]) => (
        <label key={v} className="relative cursor-pointer">
          <input type="radio" name={label} className="peer absolute inset-0 cursor-pointer opacity-0" checked={v === value} onChange={() => onChange(v)} />
          <span className="flex min-h-9 items-center rounded-lg px-3 font-medium whitespace-nowrap text-soft peer-checked:bg-raised peer-checked:text-ink peer-focus-visible:outline-2 peer-focus-visible:outline-iris hover:text-ink">{text}</span>
        </label>
      ))}
    </div>
  );
}

export const ranges: ["1h" | "6h" | "24h" | "7d" | "30d", string][] = [["1h", "1 h"], ["6h", "6 h"], ["24h", "24 h"], ["7d", "7 dní"], ["30d", "30 dní"]];

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const el = ref.current;
    el?.showModal();
    return () => el?.close();
  }, []);
  return (
    <dialog ref={ref} aria-labelledby={id} onCancel={(e) => { e.preventDefault(); onClose(); }}>
      <div className="p-5 sm:p-7">
        <div className="mb-5 flex items-start justify-between gap-4">
          <h2 id={id} className="text-2xl">{title}</h2>
          <button type="button" className="btn btn-quiet -mt-1 -mr-2 w-10 px-0" aria-label="Zavřít" onClick={onClose}>
            <svg width="14" height="14" viewBox="0 0 14 14" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="m2 2 10 10m0-10L2 12" /></svg>
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}

export function Field({ label, hint, children }: { label: string; hint?: React.ReactNode; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1.5 block font-medium">{label}</span>
      {children}
      {hint && <span className="mt-1.5 block text-sm text-soft">{hint}</span>}
    </label>
  );
}

export function Check({ label, hint, checked, onChange }: { label: string; hint?: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex gap-3">
      <input type="checkbox" className="mt-0.5 size-5 shrink-0 accent-iris" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span><span className="font-medium">{label}</span>{hint && <span className="block text-sm text-soft">{hint}</span>}</span>
    </label>
  );
}

/** Runs the submit handler, blocks double submits and shows what went wrong. */
export function Form({ submit, label, busyLabel, onCancel, danger, children }: {
  submit: () => Promise<void>; label: string; busyLabel: string; onCancel?: () => void; danger?: boolean; children?: React.ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={async (e) => {
        e.preventDefault();
        if (busy) return;
        setBusy(true); setError("");
        try { await submit(); } catch (err) { setError(message(err)); } finally { setBusy(false); }
      }}
    >
      {children}
      {error && <p role="alert" className="rounded-[9px] bg-bad/15 px-4 py-3">{error}</p>}
      <div className="flex flex-wrap justify-end gap-2">
        {onCancel && <button type="button" className="btn btn-quiet" onClick={onCancel}>Zrušit</button>}
        <button className={`btn ${danger ? "btn-danger" : "btn-main"}`} disabled={busy}>{busy ? busyLabel : label}</button>
      </div>
    </form>
  );
}

export function Confirm({ title, text, label, busyLabel, onClose, action }: {
  title: string; text: string; label: string; busyLabel: string; onClose: () => void; action: () => Promise<void>;
}) {
  return (
    <Dialog title={title} onClose={onClose}>
      <Form submit={action} label={label} busyLabel={busyLabel} onCancel={onClose} danger><p className="text-soft">{text}</p></Form>
    </Dialog>
  );
}

export function Empty({ title, text, children }: { title: string; text: string; children?: React.ReactNode }) {
  return (
    <div className="panel px-6 py-12 text-center">
      <h2 className="text-xl">{title}</h2>
      <p className="mx-auto mt-2 max-w-[52ch] text-soft">{text}</p>
      {children && <div className="mt-6 flex flex-wrap justify-center gap-2">{children}</div>}
    </div>
  );
}

export function CopyBox({ text }: { text: string }) {
  const [state, setState] = useState<"" | "ok" | "manual">("");
  const code = useRef<HTMLElement>(null);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setState("ok");
    } catch { // clipboard needs HTTPS or localhost; select the text instead
      const range = document.createRange();
      range.selectNodeContents(code.current!);
      getSelection()?.removeAllRanges();
      getSelection()?.addRange(range);
      setState("manual");
    }
    setTimeout(() => setState(""), 2500);
  };
  return (
    <div className="rounded-xl bg-sea p-4">
      <code ref={code} className="block font-mono text-[13px] leading-relaxed break-all whitespace-pre-wrap">{text}</code>
      <button type="button" className="btn mt-3" onClick={copy}>{state === "ok" ? "Zkopírováno" : state === "manual" ? "Označeno, stiskněte Ctrl+C" : "Zkopírovat příkaz"}</button>
    </div>
  );
}

// ---- toasts ----

const ToastCtx = createContext<(text: string, bad?: boolean) => void>(() => {});
export const useToast = () => useContext(ToastCtx);

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<{ id: number; text: string; bad?: boolean }[]>([]);
  const next = useRef(0);
  const add = useCallback((text: string, bad?: boolean) => {
    const id = next.current++;
    setItems((l) => [...l.slice(-2), { id, text, bad }]);
    setTimeout(() => setItems((l) => l.filter((t) => t.id !== id)), bad ? 8000 : 3500);
  }, []);
  return (
    <ToastCtx.Provider value={add}>
      {children}
      <div aria-live="polite" className="pointer-events-none fixed inset-x-4 bottom-24 z-50 flex flex-col items-center gap-2 lg:bottom-6">
        {items.map((t) => (
          <p key={t.id} className={`max-w-lg rounded-xl px-4 py-3 font-medium shadow-[0_8px_30px_#01020899] ${t.bad ? "bg-bad text-[#2e0a0a]" : "bg-ink text-sea"}`}>{t.text}</p>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

/** For actions outside a form: reports the error and returns whether it worked. */
export function useAction() {
  const toast = useToast();
  return useCallback(async (fn: () => Promise<unknown>, done?: string) => {
    try {
      await fn();
      if (done) toast(done);
      return true;
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) toast(message(e), true);
      return false;
    }
  }, [toast]);
}
