import type { Range, Server, Status } from "./api";

const nb = "\u00a0";
const num = (v: number, digits = 0) => v.toLocaleString("cs-CZ", { maximumFractionDigits: digits, minimumFractionDigits: digits });

export const percent = (v: number) => `${num(v)}${nb}%`;

export function bytes(v: number) {
  const units = ["B", "kB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${num(v, i > 1 && v < 10 ? 1 : 0)}${nb}${units[i]}`;
}
export const rate = (v: number) => `${bytes(v)}/s`;
export const degrees = (v: number) => `${num(v)}${nb}°C`;
export const ms = (v: number) => (v < 1 ? `<${nb}1${nb}ms` : v >= 10_000 ? `${num(v / 1000, 1)}${nb}s` : `${num(v)}${nb}ms`);

/** Rounds down, so 99.996 % never reads as a perfect 100 %. */
export function uptime(v: number | null) {
  if (v === null) return "–";
  const r = Math.floor(v * 100) / 100;
  return `${num(r, r === 100 ? 0 : 2)}${nb}%`;
}

export function duration(s: number) {
  s = Math.max(0, Math.round(s));
  if (s < 60) return `${s}${nb}s`;
  if (s < 3600) return `${Math.floor(s / 60)}${nb}min`;
  if (s < 86400) return `${Math.floor(s / 3600)}${nb}h ${Math.floor((s % 3600) / 60)}${nb}min`;
  return `${Math.floor(s / 86400)}${nb}d ${Math.floor((s % 86400) / 3600)}${nb}h`;
}

const d = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat("cs-CZ", o);
const time = d({ hour: "2-digit", minute: "2-digit" });
const dayTime = d({ day: "numeric", month: "numeric", hour: "2-digit", minute: "2-digit" });
const day = d({ day: "numeric", month: "numeric" });
const full = d({ day: "numeric", month: "long", year: "numeric" });

export const clock = (t: number) => time.format(t * 1000);
export const dateTime = (t: number) => dayTime.format(t * 1000);
export const shortDay = (t: number) => day.format(t * 1000);
export const date = (t: number) => full.format(t * 1000);
/** "2027-01-31" is a calendar day, not a moment, so it must not shift by time zone. */
export const isoDay = (s: string) => { const [y, m, dd] = s.split("-").map(Number); return full.format(new Date(y!, m! - 1, dd!)); };
export const moment = (t: number, range: Range) => (range === "1h" || range === "6h" ? clock(t) : dateTime(t));

export function plural(n: number, one: string, few: string, many: string) {
  return `${num(n)}${nb}${n === 1 ? one : n >= 2 && n <= 4 ? few : many}`;
}

export const list = (items: string[]) => new Intl.ListFormat("cs", { type: "conjunction" }).format(items);

export const statusText: Record<Status, string> = {
  up: "Běží", warn: "Končí certifikát", down: "Nefunguje", paused: "Pozastaveno", pending: "Čeká na data",
};

/** A running server with a nearly full disk needs attention, but it is not an outage. */
export const serverStatus = (s: Server): Status => (s.status === "up" && s.fullDisks?.length ? "warn" : s.status);
export const serverText = (s: Server) => (serverStatus(s) === "warn" ? "Dochází místo na disku" : statusText[s.status]);

export const slugify = (s: string) =>
  s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 60);
