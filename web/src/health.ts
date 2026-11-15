export interface Health {
  status: "ok" | "degraded";
  version: string;
  uptime_s: number;
  schema_version: number;
  database: string;
  ffmpeg: boolean;
  ffprobe: boolean;
}

/** Formats seconds as a short human string, e.g. 3725 -> "1h 2m". */
export function formatUptime(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s % 60}s`;
  return `${s}s`;
}

export async function fetchHealth(signal?: AbortSignal): Promise<Health> {
  const res = await fetch("/api/v1/health", { signal });
  if (!res.ok && res.status !== 503) {
    throw new Error(`Server returned ${res.status}`);
  }
  return (await res.json()) as Health;
}
