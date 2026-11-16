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

export function keyAction(key: string): PlayerAction {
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
