import { forgetAll } from "./cache";
import { get, post } from "./api";
import type { Profile } from "./profiles";

export interface User {
  id: number;
  username: string;
  role: "admin" | "viewer";
  can_download: boolean;
  /** Kids accounts only see kid-safe titles. */
  kids?: boolean;
  disabled: boolean;
  created_at: string;
  locked_until?: string;
  /** Set by the app: admin changes work from this address. */
  admin_here?: boolean;
  /** Set by the app: who is watching on this device. */
  profile?: Profile;
}

export interface AuthStatus {
  setup_needed: boolean;
  setup_allowed_here: boolean;
  user: User | null;
  login_paused_until?: string;
  /** False on the public internet address, where admin changes are off. */
  admin_here?: boolean;
  /** Who this device watches as; null shows "Who's watching?". */
  profile?: Profile | null;
}

export interface Attempt {
  username: string;
  ip: string;
  user_agent: string;
  success: boolean;
  reason?: string;
  created_at: string;
}

export const fetchStatus = () => get<AuthStatus>("/api/v1/auth/status");
export const login = (username: string, password: string, remember: boolean) =>
  post<{ user: User }>("/api/v1/auth/login", { username, password, remember }).finally(forgetAll);
export const setup = (username: string, password: string) =>
  post<{ user: User }>("/api/v1/auth/setup", { username, password, remember: true });
export const logout = () => post<void>("/api/v1/auth/logout").finally(forgetAll);
export const changePassword = (current_password: string, new_password: string) =>
  post<void>("/api/v1/auth/password", { current_password, new_password });

/** Seconds left until an ISO time, never negative. */
export function secondsUntil(iso: string | undefined, now: number = Date.now()): number {
  if (!iso) return 0;
  const t = Date.parse(iso);
  return Number.isNaN(t) ? 0 : Math.max(0, Math.ceil((t - now) / 1000));
}

/** "4:05" style countdown text. */
export function formatCountdown(seconds: number): string {
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  const mm = h > 0 ? String(m).padStart(2, "0") : String(m);
  return `${h > 0 ? `${h}:` : ""}${mm}:${String(s).padStart(2, "0")}`;
}
