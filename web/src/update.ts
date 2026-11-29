import { get, post } from "./api";

export interface UpdateStatus {
  supported: boolean;
  current: string;
  build: number;
  latest?: number;
  available: boolean;
  notes?: string;
  size_bytes?: number;
  checked_at?: string;
  error?: string;
  state: "idle" | "checking" | "downloading" | "ready" | "failed";
  progress?: number;
  rolled_back?: string;
}

export const fetchUpdate = () => get<UpdateStatus>("/api/v1/admin/update");
export const checkUpdate = () => post<UpdateStatus>("/api/v1/admin/update/check");
export const installUpdate = () => post<UpdateStatus>("/api/v1/admin/update/install");

/** Build number inside a version like "0.0.57+abc1234" (0 when unknown). */
export function buildNumber(version: string): number {
  const m = /^\d+\.\d+\.(\d+)/.exec(version.trim());
  return m ? Number(m[1]) : 0;
}

export interface NoteLine {
  kind: "heading" | "item" | "text";
  text: string;
}

/** Turns the release notes (simple markdown) into lines the page can show. */
export function noteLines(notes: string): NoteLine[] {
  const out: NoteLine[] = [];
  for (const raw of notes.split("\n")) {
    const line = raw.trim();
    if (!line) continue;
    const clean = (s: string) => s.replace(/\*\*|`/g, "").trim();
    if (/^#{1,2}\s/.test(line)) continue; // the "What changed since" title
    if (/^#{3,}\s/.test(line)) out.push({ kind: "heading", text: clean(line.replace(/^#+\s*/, "")) });
    else if (/^[-*]\s/.test(line)) out.push({ kind: "item", text: clean(line.slice(2)) });
    else out.push({ kind: "text", text: clean(line) });
  }
  return out;
}

export type RestartStep = "wait" | "done" | "went_back";

/**
 * Decides what the page does while DriveFlix restarts into a new version.
 * version is what /health answered ("" when it did not answer); sawDown is
 * whether the server has been unreachable since the restart began.
 */
export function restartStep(version: string, target: number, sawDown: boolean): RestartStep {
  if (!version) return "wait";
  if (buildNumber(version) >= target) return "done";
  return sawDown ? "went_back" : "wait";
}
