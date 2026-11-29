import { forgetAll } from "./cache";
import { del, get, patch, post } from "./api";

/** One person watching under an account. */
export interface Profile {
  id: number;
  name: string;
  kids: boolean;
  maturity: Maturity;
  color: number;
  locked: boolean;
  /** Daily screen time limit for a kids profile, in minutes (0 = none). */
  daily_minutes: number;
}

export type Maturity = "little" | "kids" | "older" | "teen";

export const maturityLevels: { id: Maturity; label: string; detail: string }[] = [
  { id: "little", label: "Little kids", detail: "G movies and TV-Y shows" },
  { id: "kids", label: "Kids", detail: "Adds TV-Y7 and TV-G" },
  { id: "older", label: "Older kids", detail: "Adds PG movies and TV-PG shows" },
  { id: "teen", label: "Teens", detail: "Adds PG-13 movies and TV-14 shows" },
];

export interface ProfilesState {
  profiles: Profile[];
  current: Profile | null;
  can_manage: boolean;
  /** Minutes each profile watched today, for grown ups. */
  today_minutes?: Record<string, number>;
}

export interface HistoryItem {
  file_id: number;
  title_id: number;
  label: string;
  thumb_url?: string;
  position_s: number;
  duration_s: number;
  completed: boolean;
  watched_at: string;
}

export interface Device {
  id: string;
  profile?: string;
  ip?: string;
  user_agent?: string;
  created_at: string;
  last_seen_at: string;
  current: boolean;
}

/** "Chrome on Windows" from a browser's user agent text. */
export function describeDevice(ua = ""): string {
  const os = /iPhone/.test(ua)
    ? "iPhone"
    : /iPad/.test(ua)
      ? "iPad"
      : /Android/.test(ua)
        ? "Android"
        : /Windows/.test(ua)
          ? "Windows"
          : /Mac OS X|Macintosh/.test(ua)
            ? "Mac"
            : /CrOS/.test(ua)
              ? "Chromebook"
              : /Linux/.test(ua)
                ? "Linux"
                : "";
  const browser = /Edg\//.test(ua)
    ? "Edge"
    : /OPR\//.test(ua)
      ? "Opera"
      : /Firefox\//.test(ua)
        ? "Firefox"
        : /Chrome\//.test(ua)
          ? "Chrome"
          : /Safari\//.test(ua)
            ? "Safari"
            : "";
  if (browser && os) return `${browser} on ${os}`;
  return browser || os || "Unknown device";
}

/** "1 h 20 min" style durations. */
export function formatMinutes(min: number): string {
  if (min < 60) return `${min} min`;
  const h = Math.floor(min / 60);
  const m = min % 60;
  return m ? `${h} h ${m} min` : `${h} h`;
}

export const fetchProfiles = () => get<ProfilesState>("/api/v1/profiles");
export const createProfile = (p: { name: string; kids: boolean; maturity?: Maturity; color?: number }) => post<ProfilesState>("/api/v1/profiles", p);
export const updateProfile = (
  id: number,
  p: Partial<{ name: string; kids: boolean; maturity: Maturity; color: number; pin: string; current_pin: string; daily_minutes: number }>,
) =>
  patch<ProfilesState>(`/api/v1/profiles/${id}`, p);
export const deleteProfile = (id: number) => del<ProfilesState>(`/api/v1/profiles/${id}`);
export const selectProfile = (id: number, secret: { pin?: string; password?: string } = {}) =>
  post<ProfilesState>(`/api/v1/profiles/${id}/select`, secret).finally(forgetAll);

/** Avatar colors (hues) a profile can pick from. */
export const PALETTE = [210, 18, 172, 45, 280, 340, 140, 196];
export const hueOf = (color: number) => PALETTE[((color % PALETTE.length) + PALETTE.length) % PALETTE.length];

/** Which face an avatar wears, stable per name. */
export function profileFace(name: string): number {
  let h = 7;
  for (const c of name) h = (h * 17 + c.charCodeAt(0)) % 9973;
  return h % 4;
}

export const fetchHistory = (id: number) => get<{ history: HistoryItem[]; today_minutes: number }>(`/api/v1/profiles/${id}/history`);
export const resetScreenTime = (id: number) => post<ProfilesState>(`/api/v1/profiles/${id}/screen-time/reset`);
export const fetchDevices = () => get<{ devices: Device[] }>("/api/v1/auth/devices").then((r) => r.devices);
export const signOutDevice = (id: string) => del<{ devices: Device[] }>(`/api/v1/auth/devices/${id}`).then((r) => r.devices);
