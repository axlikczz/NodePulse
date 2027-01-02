"use client";

import { createContext, memo, useContext, useId, useMemo, useRef, useState } from "react";
import type { Beat, Incident, Range } from "@/lib/api";
import { clock, dateTime, moment, shortDay } from "@/lib/format";

type Axis = { from: number; to: number; step: number; range: Range; hover: number | null };
const AxisCtx = createContext<Axis>({ from: 0, to: 1, step: 60, range: "1h", hover: null });
export const useAxis = () => useContext(AxisCtx);

const tickStep: Record<Range, number> = { "1h": 600, "6h": 3600, "24h": 14400, "7d": 86400, "30d": 432000 };

function ticks(from: number, to: number, range: Range) {
  const step = tickStep[range];
  const offset = new Date(to * 1000).getTimezoneOffset() * 60; // align to local hours and days
  const out: number[] = [];
  for (let t = Math.ceil((from - offset) / step) * step + offset; t <= to; t += step) out.push(t);
  return out;
}

/** Wraps lanes that share one time axis, so the crosshair runs through all of them. */
export function Timeline({ from, to, step, range, loading, legend, label, children }: {
  from: number; to: number; step: number; range: Range; loading: boolean; legend: React.ReactNode; label: string; children: React.ReactNode;
}) {
  const root = useRef<HTMLDivElement>(null);
  const [hover, setHover] = useState<number | null>(null);
  const axis = useMemo(() => ({ from, to, step, range, hover: hover === null ? null : Math.min(to, Math.max(from, hover)) }), [from, to, step, range, hover]);

  const move = (x: number) => {
    const r = root.current?.querySelector("[data-track]")?.getBoundingClientRect();
    if (!r || x < r.left || x > r.right) return setHover(null);
    setHover(from + ((x - r.left) / r.width) * (to - from));
  };
  const key = (e: React.KeyboardEvent) => {
    if (e.target !== e.currentTarget) return;
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
    if (e.key === "Escape") setHover(null);
    if (!by) return;
    e.preventDefault();
    setHover((h) => Math.min(to, Math.max(from, (h ?? to) + by * (to - from) * 0.02)));
  };
  const at = axis.hover;

  return (
    <AxisCtx.Provider value={axis}>
      <div
        ref={root} role="group" aria-label={`${label}. Use the left and right arrow keys to move through time.`} tabIndex={0}
        className={`panel touch-pan-y px-4 pt-4 pb-3 transition-opacity sm:px-6 ${loading ? "opacity-60" : ""}`}
        onPointerMove={(e) => move(e.clientX)} onPointerDown={(e) => move(e.clientX)}
        onPointerLeave={() => setHover(null)} onKeyDown={key} onBlur={() => setHover(null)}
      >
        <div className="mb-1 flex flex-wrap items-center gap-x-5 gap-y-1 text-sm text-soft">{legend}</div>
        <div key={range}>{children}</div>
        <div className="lane mt-1 h-6 text-[13px] text-faint" aria-hidden>
          <div className="track relative h-6">
            {ticks(from, to, range).map((t, i) => {
              const x = ((t - from) / (to - from)) * 100;
              if (x < 3 || x > 93) return null;
              const near = at !== null && Math.abs(((at - t) / (to - from)) * 100) < 7;
              return <span key={t} className={`absolute top-1 -translate-x-1/2 whitespace-nowrap ${i % 2 ? "max-sm:hidden" : ""} ${near ? "invisible" : ""}`} style={{ left: `${x}%` }}>{range === "7d" || range === "30d" ? shortDay(t) : clock(t)}</span>;
            })}
            {at === null && <span className="absolute top-1 right-0 text-soft">now</span>}
            {at !== null && (
              <span className="absolute top-0.5 z-10 rounded-md bg-ink px-2 py-px font-medium whitespace-nowrap text-sea" style={{ left: `${((at - from) / (to - from)) * 100}%`, transform: `translateX(-${Math.min(85, Math.max(15, ((at - from) / (to - from)) * 100))}%)` }}>{moment(at, range)}</span>
            )}
          </div>
        </div>
        <p className="sr-only" role="status">{at !== null ? `Showing ${dateTime(at)}` : ""}</p>
      </div>
    </AxisCtx.Provider>
  );
}

export function Key({ color, kind, children }: { color: string; kind: "area" | "line" | "bar" | "outage"; children: React.ReactNode }) {
  return (
    <span className="inline-flex items-center gap-2">
      <svg width="18" height="12" aria-hidden>
        {kind === "area" && <><rect y="2" width="18" height="10" fill={color} opacity="0.25" /><path d="M0 2h18" stroke={color} strokeWidth="2.5" /></>}
        {kind === "line" && <path d="M0 6h18" stroke={color} strokeWidth="2.5" />}
        {kind === "bar" && [1, 7, 13].map((x, i) => <rect key={x} x={x} y={[5, 2, 7][i]} width="4" height={12 - [5, 2, 7][i]!} rx="1" fill={color} />)}
        {kind === "outage" && <rect width="18" height="12" rx="2" fill={color} opacity="0.45" />}
      </svg>
      {children}
    </span>
  );
}

export function Lane({ name, value, height, index = 0, outages = [], grid, children }: {
  name: React.ReactNode; value: React.ReactNode; height: number; index?: number; outages?: Incident[]; grid?: string; children: React.ReactNode;
}) {
  const { from, to, hover } = useAxis();
  const x = (t: number) => ((Math.min(to, Math.max(from, t)) - from) / (to - from)) * 100;
  return (
    <div className="lane border-t border-line/60 py-2 first-of-type:border-0 lg:py-0">
      <div className="min-w-0">{name}</div>
      <div data-track className="track relative max-lg:mt-2" style={{ height }}>
        {grid && <><i className="absolute inset-x-0 top-[10%] h-px bg-line/60" /><i className="absolute inset-x-0 top-[55%] h-px bg-line/60" /><i className="absolute inset-x-0 bottom-0 h-px bg-line" /></>}
        <div className="draw absolute inset-0" style={{ "--lane": Math.min(index, 10) } as React.CSSProperties}>
        {children}
        {outages.filter((o) => !o.endedAt || o.endedAt > from).map((o) => (
          <i key={o.id} title={`Outage since ${dateTime(o.startedAt)}`} className={`absolute inset-y-0 min-w-[3px] rounded-[3px] bg-bad/35 ${o.endedAt ? "" : "alarm"}`} style={{ left: `${x(o.startedAt)}%`, width: `${x(o.endedAt || to) - x(o.startedAt)}%` }} />
        ))}
        </div>
        {grid && <span className="absolute top-[10%] left-0 -translate-y-1/2 rounded-sm bg-panel pr-2 text-[13px] text-faint">{grid}</span>}
        {hover !== null && <i className="pointer-events-none absolute inset-y-0 z-10 w-px bg-ink/80 lg:-inset-y-px" style={{ left: `${x(hover)}%` }} />}
      </div>
      <div className="text-right lg:text-left">{value}</div>
    </div>
  );
}

type Sample = { t: number };

/** Nearest sample to the crosshair, or null inside a gap. */
export function nearest<T extends Sample>(list: T[], t: number, step: number): T | null {
  let best: T | null = null;
  for (const p of list) if (!best || Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
  return best && Math.abs(best.t - t) <= Math.max(step * 1.6, 90) ? best : null;
}

export type Series<T> = { color: string; kind: "area" | "line"; value: (p: T) => number | null };

const TOP = 10; // percent of headroom, so peaks and the 2px stroke are not clipped

function paths<T extends Sample>(points: T[], s: Series<T>, max: number, from: number, to: number, gap: number) {
  let line = "", area = "", start = 0, prev: { t: number; x: number } | null = null;
  const close = () => { if (prev) area += `L${prev.x} 100L${start} 100Z`; prev = null; };
  for (const p of points) {
    const v = s.value(p);
    if (v === null || p.t < from - gap) { close(); continue; }
    const x = Math.round(((p.t - from) / (to - from)) * 100000) / 100;
    const y = Math.round((100 - Math.min(1, Math.max(0, v / max)) * (100 - TOP)) * 100) / 100;
    if (prev && p.t - prev.t > gap) close();
    if (!prev) { line += `M${x} ${y}h.01`; area += `M${x} 100V${y}`; start = x; } else { line += `L${x} ${y}`; area += `L${x} ${y}`; }
    prev = { t: p.t, x };
  }
  close();
  return { line, area };
}

function PlotInner<T extends Sample>({ points, series, max, from, to, step }: { points: T[]; series: Series<T>[]; max: number; from: number; to: number; step: number }) {
  const gap = Math.max(step * 2.5, 150);
  return (
    <svg className="absolute inset-0 size-full overflow-hidden" viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden>
      {series.map((s, i) => {
        const p = paths(points, s, max, from, to, gap);
        return (
          <g key={i}>
            {s.kind === "area" && <path d={p.area} fill={s.color} opacity="0.2" />}
            <path d={p.line} fill="none" stroke={s.color} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
          </g>
        );
      })}
    </svg>
  );
}
const Memo = memo(PlotInner) as typeof PlotInner;

export function Plot<T extends Sample>({ points, series, max, live }: { points: T[]; series: Series<T>[]; max: number; live?: boolean }) {
  const { from, to, step, hover } = useAxis();
  const last = points.at(-1);
  const hit = hover === null ? null : nearest(points, hover, step);
  const mark = hit ?? (live && hover === null ? last : null);
  return (
    <>
      <Memo points={points} series={series} max={max} from={from} to={to} step={step} />
      {mark && mark.t >= from && series.map((s, i) => {
        const v = s.value(mark);
        if (v === null) return null;
        const beating = !hit && i === 0;
        return (
          <i key={beating ? `b${to}` : i} className={`absolute size-2 rounded-full ring-2 ring-panel ${beating ? "beat" : ""}`}
            style={{ left: `calc(${Math.min(100, ((mark.t - from) / (to - from)) * 100)}% - 4px)`, top: `calc(${100 - Math.min(1, Math.max(0, v / max)) * (100 - TOP)}% - 4px)`, background: s.color }} />
        );
      })}
    </>
  );
}

/** One bar per slot: height is the response time, a full red bar is a failure. */
export const Beats = memo(function Beats({ beats, from, to, step }: { beats: Beat[]; from: number; to: number; step: number }) {
  const id = useId();
  const shown = beats.filter((b) => b.t >= from - step);
  const max = Math.max(1, ...shown.map((b) => b.latency ?? 0));
  const slot = (step / (to - from)) * 1000;
  // a check can run less often than one slot; widen the bars up to the real spacing
  const spacing = shown.length > 2 ? Math.min(...shown.slice(1).map((b, i) => b.t - shown[i]!.t)) : step;
  const width = Math.max(slot, Math.min(slot * 4, (spacing / (to - from)) * 1000));
  return (
    <svg className="absolute inset-0 size-full overflow-hidden" viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden>
      <defs><clipPath id={id}><rect width="1000" height="100" /></clipPath></defs>
      <g clipPath={`url(#${id})`}>
        {shown.map((b) => {
          const h = b.ok ? 14 + Math.sqrt((b.latency ?? 0) / max) * 62 : 92;
          return <rect key={b.t} x={((b.t - from) / (to - from)) * 1000} y={100 - h} width={width * 0.72} height={h} className={b.ok ? "fill-[#258bff]" : "fill-bad"} />;
        })}
      </g>
    </svg>
  );
});
