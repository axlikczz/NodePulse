import type { Incident } from "./api";

function cell(value: string) {
  // Protect user-controlled names and reasons from spreadsheet formula evaluation.
  const text = /^[\s\uFEFF]*[=+@-]/.test(value) ? "'" + value : value;
  return '"' + text.replaceAll('"', '""') + '"';
}

export function downloadIncidents(items: Incident[]) {
  const iso = (ts: number) => new Date(ts * 1000).toISOString();
  const rows = [
    ["Název", "Typ", "Začátek (UTC)", "Konec (UTC)", "Délka (s)", "Příčina"],
    ...items.map(i => [
      i.subjectName, i.subjectKind, iso(i.startedAt), i.endedAt ? iso(i.endedAt) : "",
      i.endedAt ? String(i.endedAt - i.startedAt) : "", i.reason,
    ]),
  ];
  const csv = rows.map(row => row.map(cell).join(";")).join("\r\n");
  const link = document.createElement("a");
  link.href = URL.createObjectURL(new Blob(["\uFEFF", csv], { type: "text/csv;charset=utf-8" }));
  link.download = "nodepulse-vypadky-" + new Date().toISOString().slice(0, 10) + ".csv";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 10000);
}
