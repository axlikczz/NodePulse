export type Status = "pending" | "up" | "warn" | "down" | "paused";

export type Host = {
  hostname: string; os: string; kernel: string; arch: string; model: string;
  cores: number; agentVersion: string; docker: boolean; control: boolean;
};
export type Disk = { mount: string; used: number; total: number };
export type Metrics = {
  ts: number; cpu: number; load1: number; memUsed: number; memTotal: number;
  swapUsed: number; swapTotal: number; disks: Disk[]; rx: number; tx: number;
  uptime: number; temp: number | null;
};
export type Server = {
  local?: boolean;
  fullDisks?: string[];
  id: string; name: string; createdAt: number; lastSeen: number; status: Status;
  host: Host | null; last: Metrics | null; uptime: number | null; containers: number; running: number;
};
export type Container = {
  id: string; name: string; image: string; state: string; health: string; ports: string[];
  cpu: number; memUsed: number; memLimit: number; protected: boolean;
};
export type MonitorKind = "http" | "tls" | "minecraft";
export type MinecraftInfo = { online: number; max: number; version: string; motd: string };
export type TlsInfo = { issuer: string; names: string[] | null };
export type Monitor = {
  id: string; name: string; kind: MonitorKind; target: string; interval: number; timeout: number;
  retries: number; expected: string; keyword: string; certDays: number; paused: boolean; status: Status;
  lastCheck: number; latency: number; error: string; certExpires: number;
  info: MinecraftInfo | TlsInfo | null; uptime: number | null;
};
export type Point = { t: number; cpu: number; mem: number; disk: number; rx: number; tx: number; load: number; temp: number | null };
export type Beat = { t: number; ok: boolean; latency: number | null };
export type Range = "1h" | "6h" | "24h" | "7d" | "30d";
export type TimelineData = { range: Range; from: number; to: number; step: number; servers: Record<string, Point[]>; monitors: Record<string, Beat[]> };
export type Incident = { id: string; subjectKind: string; subjectId: string; subjectName: string; startedAt: number; endedAt: number; reason: string };
export type Channel = { id: string; name: string; kind: "discord" | "telegram"; chatId: string; enabled: boolean; lastSent: number; lastError: string };
export type StatusItem = { kind: "server" | "monitor"; id: string; label: string };
export type StatusPage = { id: string; slug: string; title: string; description: string; items: StatusItem[] };
export type Day = { day: string; uptime: number | null };
export type PublicPage = {
  title: string; description: string; updatedAt: number;
  items: { label: string; kind: string; status: Status; uptime: number | null; days: Day[] }[];
  incidents: { label: string; startedAt: number; endedAt: number }[];
};
export type Session = { setupRequired: boolean; user: { id: string; username: string } | null; version: string };

export class ApiError extends Error {
  constructor(message: string, readonly status: number) { super(message); }
}

export const SIGNED_OUT = "nodepulse:signed-out";

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: method === "GET" ? undefined : { "Content-Type": "application/json" },
      body: method === "GET" ? undefined : JSON.stringify(body ?? {}),
    });
  } catch {
    throw new ApiError("NodePulse is not responding. Check your connection and try again.", 0);
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && path !== "/api/login") window.dispatchEvent(new Event(SIGNED_OUT));
    throw new ApiError(data?.error ?? `The server returned error ${res.status}.`, res.status);
  }
  return data as T;
}

export const message = (e: unknown) => (e instanceof Error ? e.message : "Something went wrong.");
