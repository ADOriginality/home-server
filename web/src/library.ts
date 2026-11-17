import { get, post } from "./api";

export interface Job {
  id: number;
  type: string;
  status: "queued" | "running" | "done" | "failed";
  payload: ScanResult | Record<string, never>;
  error?: string;
  created_at: string;
  finished_at?: string;
}

export interface ScanResult {
  found: number;
  added: number;
  changed: number;
  renamed: number;
  removed: number;
  unplaced: number;
  probe_errors: number;
  duration_ms: number;
}

export interface FileNote {
  rel_path: string;
  reason: string;
}

export interface LibrarySummary {
  videos?: number;
  movies: number;
  shows: number;
  episodes: number;
  files: number;
  unplaced: FileNote[];
  problems: FileNote[];
  scanning: boolean;
  last_scan: Job | null;
  needs_match: TitleItem[];
  tmdb_configured: boolean;
  metadata_running: boolean;
}

export interface TitleItem {
  id: number;
  kind: "movie" | "show";
  section?: "library" | "videos";
  name: string;
  year?: number;
  episodes: number;
  seasons: number;
  poster_url?: string;
  overview?: string;
  metadata_status: "pending" | "matched" | "unmatched" | "error";
  metadata_error?: string;
}

export interface TMDBResult {
  id: number;
  name: string;
  year?: number;
  overview?: string;
}

export const fetchSummary = () => get<LibrarySummary>("/api/v1/admin/library");

export const fetchTitles = () => get<{ titles: TitleItem[] }>("/api/v1/titles").then((r) => r.titles);

export async function searchTMDB(kind: string, q: string, year?: number): Promise<TMDBResult[]> {
  const params = new URLSearchParams({ kind, q });
  if (year) params.set("year", String(year));
  const r = await get<{ results: TMDBResult[] }>(`/api/v1/admin/metadata/search?${params}`);
  return r.results;
}

export const fixMatch = (titleId: number, tmdbId: number) =>
  post<unknown>(`/api/v1/admin/titles/${titleId}/match`, { tmdb_id: tmdbId }).then(() => undefined);

export async function startScan(): Promise<void> {
  try {
    await post<unknown>("/api/v1/admin/scan");
  } catch (e) {
    if (!(e instanceof Error && "status" in e && (e as { status: number }).status === 409)) throw e;
  }
}

/** Short label for a title in the status list, e.g. "Up (2009)". */
export function titleLabel(t: Pick<TitleItem, "name" | "year">): string {
  return t.year ? `${t.name} (${t.year})` : t.name;
}

/** Describes a show's size, e.g. "2 seasons, 13 episodes". */
export function showSize(t: Pick<TitleItem, "seasons" | "episodes">): string {
  const s = `${t.seasons} season${t.seasons === 1 ? "" : "s"}`;
  const e = `${t.episodes} episode${t.episodes === 1 ? "" : "s"}`;
  return `${s}, ${e}`;
}

/** One line describing the last scan. */
export function describeScan(job: Job | null, scanning: boolean): string {
  if (scanning) return "Scanning the drive now...";
  if (!job) return "Not scanned yet.";
  if (job.status === "failed") return `Last scan failed: ${job.error ?? "unknown error"}`;
  const r = job.payload as Partial<ScanResult>;
  const parts: string[] = [`${r.found ?? 0} video files`];
  if (r.added) parts.push(`${r.added} new`);
  if (r.removed) parts.push(`${r.removed} removed`);
  if (r.renamed) parts.push(`${r.renamed} moved`);
  const ms = r.duration_ms ?? 0;
  const took = ms < 1000 ? "under a second" : `${(ms / 1000).toFixed(1)}s`;
  return `Last scan: ${parts.join(", ")} in ${took}.`;
}
