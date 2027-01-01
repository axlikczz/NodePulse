import Link from "next/link";
import type { Incident } from "@/lib/api";
import { dateTime, duration } from "@/lib/format";
import { StatusMark } from "./ui";

export function Incidents({ items, named = true }: { items: Incident[]; named?: boolean }) {
  return (
    <ul className="panel px-4 sm:px-6">
      {items.map((i) => (
        <li key={i.id} className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 border-t border-line/60 py-3.5 first:border-0">
          <div className="flex min-w-0 gap-3">
            <span className="pt-1"><StatusMark status={i.endedAt ? "up" : "down"} /></span>
            <div className="min-w-0">
              {named && <p><Link className="font-semibold hover:underline" href={`/${i.subjectKind}?id=${i.subjectId}`}>{i.subjectName}</Link></p>}
              <p className={`break-words ${named ? "text-sm text-soft" : ""}`}>{i.reason[0]?.toUpperCase()}{i.reason.slice(1)}</p>
            </div>
          </div>
          <p className="text-sm text-soft max-sm:pl-[26px]">{dateTime(i.startedAt)}, {i.endedAt ? `trval ${duration(i.endedAt - i.startedAt)}` : <strong className="font-semibold text-ink">stále trvá</strong>}</p>
        </li>
      ))}
    </ul>
  );
}
