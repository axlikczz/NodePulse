"use client";

import { useState } from "react";
import type { Day } from "@/lib/api";
import { isoDay, uptime } from "@/lib/format";

/** Ninety days of availability; phones show the last forty-five. */
export function Days({ days, label }: { days: Day[]; label: string }) {
  const [active, setActive] = useState<number | null>(null);
  const day = active === null ? null : days[active];
  const known = days.filter((d) => d.uptime !== null).length;
  const color = (u: number | null) => (u === null ? "bg-line" : u >= 99.95 ? "bg-good" : u >= 97 ? "bg-warn" : "bg-bad");
  return (
    <div>
      <div
        role="img" aria-label={`${label}: daily availability, data for ${known} of ${days.length} days`}
        className="grow-bars flex h-9 touch-pan-y gap-[2px]" onPointerLeave={() => setActive(null)}
        onPointerMove={(e) => { const i = (document.elementFromPoint(e.clientX, e.clientY) as HTMLElement | null)?.dataset.day; if (i) setActive(Number(i)); }}
        onPointerDown={(e) => { const i = (e.target as HTMLElement).dataset.day; if (i) setActive(Number(i)); }}
      >
        {days.map((d, i) => (
          <i key={d.day} data-day={i} style={{ "--i": i } as React.CSSProperties} className={`h-full min-w-0 flex-1 rounded-[2px] ${color(d.uptime)} ${i < days.length - 45 ? "max-sm:hidden" : ""} ${active === i ? "brightness-125" : active !== null ? "opacity-70" : ""}`} />
        ))}
      </div>
      <p className="mt-1.5 flex justify-between text-sm text-faint">
        {day ? <span className="text-ink">{isoDay(day.day)}: {day.uptime === null ? "no data" : `${uptime(day.uptime)} available`}</span> : <><span><span className="sm:hidden">45 days ago</span><span className="max-sm:hidden">90 days ago</span></span><span>Today</span></>}
      </p>
    </div>
  );
}
