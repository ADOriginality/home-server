/** Formats seconds as 1:02:03 or 4:05. */
export function formatTime(total: number): string {
  if (!Number.isFinite(total) || total < 0) total = 0;
  const s = Math.floor(total);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

/** Progress is saved every 10 seconds of playback, and on pause/exit. */
export const SAVE_EVERY_S = 10;

export function shouldSave(lastSavedAt: number | null, position: number): boolean {
  if (lastSavedAt === null) return position > 0;
  return Math.abs(position - lastSavedAt) >= SAVE_EVERY_S;
}

/** The "Next episode" card shows during the last 20 seconds. */
export function showNextCard(position: number, duration: number, hasNext: boolean): boolean {
  return hasNext && duration > 30 && duration - position <= 20 && position > 0;
}

/** Fraction watched for progress bars, clamped to 0..1. */
export function fraction(position?: number, duration?: number): number {
  if (!position || !duration || duration <= 0) return 0;
  return Math.min(1, Math.max(0, position / duration));
}

type CanPlay = (type: string) => string;

/**
 * Codecs this browser can play, sent to the server so it can choose direct
 * play, remux or transcode. canPlay is HTMLVideoElement.canPlayType.
 */
export function detectCaps(canPlay: CanPlay, nativeHLS: boolean, mse: boolean): string {
  const caps = ["h264", "aac", "mp3"];
  const yes = (t: string) => canPlay(t) !== "";
  if (yes('video/mp4; codecs="hvc1.1.6.L93.B0"') || yes('video/mp4; codecs="hev1.1.6.L93.B0"')) caps.push("hevc");
  if (yes('video/webm; codecs="vp9"')) caps.push("vp9");
  if (yes('video/mp4; codecs="av01.0.05M.08"')) caps.push("av1");
  if (yes('audio/mp4; codecs="ac-3"')) caps.push("ac3");
  if (yes('audio/mp4; codecs="ec-3"')) caps.push("eac3");
  if (yes('audio/webm; codecs="opus"')) caps.push("opus");
  if (nativeHLS || mse) caps.push("hls");
  return caps.join(",");
}

/** Keyboard shortcuts in the player. */
export type PlayerAction = "toggle" | "back10" | "fwd10" | "volUp" | "volDown" | "fullscreen" | "mute" | "captions" | null;

export function keyAction(key: string, mods: { ctrlKey?: boolean; metaKey?: boolean; altKey?: boolean } = {}): PlayerAction {
  // Leave browser shortcuts (Ctrl+F, Cmd+L...) alone.
  if (mods.ctrlKey || mods.metaKey || mods.altKey) return null;
  switch (key) {
    case " ":
    case "k":
    case "K":
      return "toggle";
    case "ArrowLeft":
    case "j":
      return "back10";
    case "ArrowRight":
    case "l":
      return "fwd10";
    case "ArrowUp":
      return "volUp";
    case "ArrowDown":
      return "volDown";
    case "f":
    case "F":
      return "fullscreen";
    case "m":
    case "M":
      return "mute";
    case "c":
    case "C":
      return "captions";
    default:
      return null;
  }
}

/** Choices remembered on this device between videos. */
export interface PlayerPrefs {
  volume: number;
  muted: boolean;
  /** Subtitle language last picked ("" = a track with no language), or "off". */
  subtitles: string;
  /** Picture quality: auto saves data away from home. */
  quality: Quality;
  /** Play the next episode automatically when one ends. */
  autoplay: boolean;
}

export type Quality = "auto" | "original" | "saver";

const PREFS_KEY = "driveflix.player";
export const defaultPrefs: PlayerPrefs = { volume: 1, muted: false, subtitles: "off", quality: "auto", autoplay: true };

export function loadPrefs(store: Pick<Storage, "getItem"> | undefined = globalThis.localStorage): PlayerPrefs {
  try {
    const raw = JSON.parse(store?.getItem(PREFS_KEY) ?? "null") as Partial<PlayerPrefs> | null;
    if (!raw || typeof raw !== "object") return { ...defaultPrefs };
    const volume = typeof raw.volume === "number" && raw.volume >= 0 && raw.volume <= 1 ? raw.volume : 1;
    const quality: Quality = raw.quality === "original" || raw.quality === "saver" ? raw.quality : "auto";
    return { volume, muted: raw.muted === true, subtitles: typeof raw.subtitles === "string" ? raw.subtitles : "off", quality, autoplay: raw.autoplay !== false };
  } catch {
    return { ...defaultPrefs };
  }
}

export function savePrefs(p: Partial<PlayerPrefs>, store: Pick<Storage, "getItem" | "setItem"> | undefined = globalThis.localStorage) {
  try {
    store?.setItem(PREFS_KEY, JSON.stringify({ ...loadPrefs(store), ...p }));
  } catch {
    // Private browsing or storage full: the choice just is not remembered.
  }
}

/**
 * Picks the subtitle track to show: the remembered language if this video
 * has it, else a forced track (foreign dialogue only), else none.
 */
export function pickSubtitle(subs: { id: string; language?: string; forced?: boolean }[], pref: string): string {
  if (pref !== "off") {
    const match = subs.find((s) => !s.forced && (s.language ?? "") === pref) ?? subs.find((s) => (s.language ?? "") === pref);
    if (match) return match.id;
  }
  return subs.find((s) => s.forced)?.id ?? "off";
}

export const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2];

/** What the network looks like, from navigator.connection where browsers share it. */
export interface NetInfo {
  saveData?: boolean;
  type?: string;
}

export function netInfo(): NetInfo {
  const c = (navigator as Navigator & { connection?: { saveData?: boolean; type?: string } }).connection;
  return { saveData: c?.saveData, type: c?.type };
}

/**
 * Picks the video to play. Auto uses the data saver copy away from home,
 * on mobile data or with the phone's data saver on, and full quality at
 * home. Without a copy, the original is the only choice.
 */
export function pickSource(
  pb: { url?: string; saver_url?: string; at_home: boolean },
  quality: Quality,
  net: NetInfo = {},
): { url?: string; saver: boolean } {
  if (!pb.saver_url) return { url: pb.url, saver: false };
  if (!pb.url) return { url: pb.saver_url, saver: true };
  const saver = quality === "saver" || (quality === "auto" && (!pb.at_home || !!net.saveData || net.type === "cellular"));
  return saver ? { url: pb.saver_url, saver: true } : { url: pb.url, saver: false };
}

/** After this many episodes in a row with no touch, ask before playing more. */
export const STILL_WATCHING_AFTER = 3;

/**
 * What to do when a video ends: play the next one, ask "Still watching?",
 * or stop (no next video, autoplay off, or the sleep timer said so).
 */
export function onEndedAction(o: { hasNext: boolean; autoplay: boolean; autoCount: number; sleepAtEnd: boolean }): "next" | "ask" | "stop" {
  if (!o.hasNext || !o.autoplay || o.sleepAtEnd) return "stop";
  return o.autoCount >= STILL_WATCHING_AFTER ? "ask" : "next";
}

/** Where a resume jump should land: never past the end of the video. */
export function clampSeek(target: number, duration: number): number {
  if (!(duration > 0)) return target;
  return Math.max(0, Math.min(target, duration - 3));
}

/** Double tap seeking: left third back, right third forward. */
export function tapZone(x: number, width: number): "back" | "forward" | "middle" {
  if (width <= 0) return "middle";
  const f = x / width;
  return f < 0.35 ? "back" : f > 0.65 ? "forward" : "middle";
}

export const SLEEP_CHOICES: { id: string; label: string; minutes?: number }[] = [
  { id: "off", label: "Off" },
  { id: "15", label: "15 minutes", minutes: 15 },
  { id: "30", label: "30 minutes", minutes: 30 },
  { id: "60", label: "1 hour", minutes: 60 },
  { id: "end", label: "End of this video" },
];
