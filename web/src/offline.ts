import { get } from "./api";

/** One video saved inside the app (Android, installed or in Chrome). */
export interface SavedVideo {
  fileId: number;
  titleId?: number;
  label: string;
  filename: string;
  size: number;
  savedAt: string;
}

const INDEX_KEY = "driveflix.offline";

export function isIOS(ua = navigator.userAgent, touch = navigator.maxTouchPoints): boolean {
  return /iPad|iPhone|iPod/.test(ua) || (/Macintosh/.test(ua) && touch > 1);
}

/**
 * In-app saving uses the Origin Private File System. iPhone and iPad are
 * excluded on purpose: Safari caps and may clear site storage, so there
 * the Download button saves to the Files app instead.
 */
export function canSaveInApp(): boolean {
  return typeof navigator !== "undefined" && !!navigator.storage?.getDirectory && !isIOS();
}

export function listSaved(): SavedVideo[] {
  try {
    return JSON.parse(localStorage.getItem(INDEX_KEY) ?? "[]") as SavedVideo[];
  } catch {
    return [];
  }
}

function writeIndex(list: SavedVideo[]) {
  localStorage.setItem(INDEX_KEY, JSON.stringify(list));
}

const fileName = (id: number) => `video-${id}`;

export interface DownloadLink {
  url: string;
  filename: string;
  size: number;
  playable: boolean;
  /** The smaller data saver copy, when one is ready. */
  saver?: { url: string; filename: string; size: number };
}

type Version = { url: string; filename: string; size: number };
const pick = (link: DownloadLink, saver: boolean): Version => (saver && link.saver ? link.saver : link);

export const getDownloadLink = (fileId: number) => get<DownloadLink>(`/api/v1/media/${fileId}/download-link`);

/** Starts a normal browser download (Files app on iPhone, Downloads elsewhere). */
export async function downloadToDevice(fileId: number, saver = false, known?: DownloadLink): Promise<void> {
  const link = pick(known ?? (await getDownloadLink(fileId)), saver);
  const a = document.createElement("a");
  a.href = link.url;
  a.download = link.filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
}

/** Saves a video into the app's private storage, reporting progress 0..1. */
export async function saveInApp(
  fileId: number,
  label: string,
  titleId: number | undefined,
  onProgress: (f: number) => void,
  saver = false,
  known?: DownloadLink,
): Promise<void> {
  const link = pick(known ?? (await getDownloadLink(fileId)), saver);
  const est = await navigator.storage.estimate?.();
  if (est?.quota && est.usage !== undefined && est.quota - est.usage < link.size * 1.05) {
    throw new Error("Not enough free space on this device for this video.");
  }
  await navigator.storage.persist?.();
  const res = await fetch(link.url);
  if (!res.ok || !res.body) throw new Error(`Download failed (${res.status}).`);
  const dir = await navigator.storage.getDirectory();
  const handle = await dir.getFileHandle(fileName(fileId), { create: true });
  const writable = await handle.createWritable();
  const total = link.size || Number(res.headers.get("Content-Length")) || 0;
  let done = 0;
  const reader = res.body.getReader();
  try {
    for (;;) {
      const { value, done: end } = await reader.read();
      if (end) break;
      await writable.write(value);
      done += value.byteLength;
      if (total) onProgress(done / total);
    }
    await writable.close();
  } catch (e) {
    await writable.abort().catch(() => undefined);
    await dir.removeEntry(fileName(fileId)).catch(() => undefined);
    throw e;
  }
  const list = listSaved().filter((v) => v.fileId !== fileId);
  list.unshift({ fileId, titleId, label, filename: link.filename, size: done, savedAt: new Date().toISOString() });
  writeIndex(list);
}

export async function removeSaved(fileId: number): Promise<void> {
  const dir = await navigator.storage.getDirectory();
  await dir.removeEntry(fileName(fileId)).catch(() => undefined);
  writeIndex(listSaved().filter((v) => v.fileId !== fileId));
}

/** A blob URL for playing a saved video offline. Revoke it when done. */
export async function savedVideoURL(fileId: number): Promise<string> {
  const dir = await navigator.storage.getDirectory();
  const file = await (await dir.getFileHandle(fileName(fileId))).getFile();
  return URL.createObjectURL(file);
}

export function formatBytes(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)} GB`;
  if (n >= 1e6) return `${Math.round(n / 1e6)} MB`;
  return `${Math.max(1, Math.round(n / 1e3))} KB`;
}
