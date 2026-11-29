import { get, patch, post } from "./api";
import type { Attempt, User } from "./auth";

export const listUsers = () => get<{ users: User[] }>("/api/v1/admin/users").then((r) => r.users);
export const createViewer = (username: string, password: string, can_download: boolean, kids = false) =>
  post<{ user: User }>("/api/v1/admin/users", { username, password, can_download, kids });
export const updateUser = (id: number, p: Partial<{ username: string; password: string; disabled: boolean; can_download: boolean; kids: boolean; unlock: boolean }>) =>
  patch<{ user: User }>(`/api/v1/admin/users/${id}`, p);
export const revokeSessions = (id: number) => post<void>(`/api/v1/admin/users/${id}/revoke-sessions`);
export const fetchAuthLog = () => get<{ attempts: Attempt[]; login_paused_until?: string }>("/api/v1/admin/auth-log");
export const resumeLogins = () => post<void>("/api/v1/admin/login-pause/resume");

export interface RemoteStatus {
  enabled: boolean;
  state: "off" | "starting" | "needs_login" | "running" | "error";
  hostname: string;
  public_url?: string;
  tailnet_url?: string;
  login_url?: string;
  error?: string;
  funnel_ok: boolean;
  cert_ready: boolean;
  cert_error?: string;
}

export const fetchRemote = () => get<RemoteStatus>("/api/v1/admin/remote");
export const configureRemote = (enabled: boolean, auth_key = "") => post<RemoteStatus>("/api/v1/admin/remote", { enabled, auth_key });

export interface AdminStatus {
  version: string;
  uptime_s: number;
  disk?: { free_bytes: number; total_bytes: number };
  low_space?: boolean;
  last_backup?: string;
  recovered_from?: string;
  watching: { username: string; label: string; seen: string }[];
  storage?: { movies: number; shows: number; videos: number; saver: number };
}

export const fetchAdminStatus = () => get<AdminStatus>("/api/v1/admin/status");
export const fetchLogs = () => get<{ lines: string[] }>("/api/v1/admin/logs").then((r) => r.lines);
export const shutdownServer = () => post<unknown>("/api/v1/admin/shutdown");

export interface Settings {
  tmdb_key_set: boolean;
  tmdb_key_hint?: string;
  tmdb_from_env?: boolean;
  bind_lan: boolean;
  rescan_minutes: number;
  port: number;
  videos_folder: string;
  restart_needed: boolean;
  saver_copies: boolean;
  saver_remote_only: boolean;
  saver?: { running: boolean; done: number; total: number; current?: string; ready: number; waiting: number; failed: number; size_bytes: number };
}

export const fetchSettings = () => get<Settings>("/api/v1/admin/settings");
export const saveSettings = (p: Partial<{ tmdb_key: string; bind_lan: boolean; rescan_minutes: number; saver_copies: boolean; saver_remote_only: boolean }>) =>
  patch<Settings>("/api/v1/admin/settings", p);
export const deleteSaverCopies = () => post<Settings>("/api/v1/admin/saver/delete");
export const backupNow = () => post<AdminStatus>("/api/v1/admin/backup");
