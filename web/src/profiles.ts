import { del, get, patch, post } from "./api";

/** One person watching under an account. */
export interface Profile {
  id: number;
  name: string;
  kids: boolean;
  maturity: Maturity;
  color: number;
  locked: boolean;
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
}

export const fetchProfiles = () => get<ProfilesState>("/api/v1/profiles");
export const createProfile = (p: { name: string; kids: boolean; maturity?: Maturity; color?: number }) => post<ProfilesState>("/api/v1/profiles", p);
export const updateProfile = (id: number, p: Partial<{ name: string; kids: boolean; maturity: Maturity; color: number; pin: string }>) =>
  patch<ProfilesState>(`/api/v1/profiles/${id}`, p);
export const deleteProfile = (id: number) => del<ProfilesState>(`/api/v1/profiles/${id}`);
export const selectProfile = (id: number, secret: { pin?: string; password?: string } = {}) =>
  post<ProfilesState>(`/api/v1/profiles/${id}/select`, secret);

/** Avatar colors (hues) a profile can pick from. */
export const PALETTE = [210, 18, 172, 45, 280, 340, 140, 196];
export const hueOf = (color: number) => PALETTE[((color % PALETTE.length) + PALETTE.length) % PALETTE.length];

/** Which face an avatar wears, stable per name. */
export function profileFace(name: string): number {
  let h = 7;
  for (const c of name) h = (h * 17 + c.charCodeAt(0)) % 9973;
  return h % 4;
}
