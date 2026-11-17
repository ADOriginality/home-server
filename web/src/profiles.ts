/**
 * Accounts that have signed in on this device, for the "Who's watching?"
 * screen. Only names live here (never passwords), in this browser only;
 * "Manage profiles" removes them.
 */
export interface Profile {
  username: string;
  kids?: boolean;
  /** Avatar color, chosen so profiles on one device never match. */
  hue?: number;
}

const PALETTE = [210, 18, 172, 45, 280, 340, 140, 196];

const KEY = "driveflix.profiles";

export function listProfiles(store: Pick<Storage, "getItem"> | undefined = globalThis.localStorage): Profile[] {
  try {
    const v = JSON.parse(store?.getItem(KEY) ?? "[]") as unknown;
    if (!Array.isArray(v)) return [];
    return v
      .filter((p): p is Profile => !!p && typeof (p as Profile).username === "string" && (p as Profile).username !== "")
      .slice(0, 8)
      .reduce<Profile[]>((out, p) => {
        let hue = typeof p.hue === "number" ? p.hue : profileHue(p.username);
        if (out.some((x) => x.hue === hue)) hue = PALETTE.find((h) => !out.some((x) => x.hue === h)) ?? hue;
        out.push({ username: p.username, kids: p.kids === true, hue });
        return out;
      }, []);
  } catch {
    return [];
  }
}

function write(list: Profile[], store: Pick<Storage, "setItem"> | undefined) {
  try {
    store?.setItem(KEY, JSON.stringify(list));
  } catch {
    // Storage blocked: the picker just stays empty.
  }
}

/** Puts an account first in the picker (most recent first). */
export function rememberProfile(p: Profile, store: Pick<Storage, "getItem" | "setItem"> | undefined = globalThis.localStorage) {
  const all = listProfiles(store);
  const same = all.find((x) => x.username.toLowerCase() === p.username.toLowerCase());
  const rest = all.filter((x) => x !== same);
  let hue = same?.hue ?? profileHue(p.username);
  if (!same && rest.some((x) => x.hue === hue)) hue = PALETTE.find((h) => !rest.some((x) => x.hue === h)) ?? hue;
  write([{ username: p.username, kids: !!p.kids, hue }, ...rest].slice(0, 8), store);
}

export function forgetProfile(username: string, store: Pick<Storage, "getItem" | "setItem"> | undefined = globalThis.localStorage) {
  write(
    listProfiles(store).filter((x) => x.username.toLowerCase() !== username.toLowerCase()),
    store,
  );
}

/** A stable color for each name. */
export function profileHue(username: string): number {
  let h = 0;
  for (const c of username.toLowerCase()) h = (h * 31 + c.charCodeAt(0)) % 360;
  // Spread out around the wheel in friendly steps.
  return PALETTE[h % PALETTE.length];
}

/** Which face an avatar wears, also stable per name. */
export function profileFace(username: string): number {
  let h = 7;
  for (const c of username) h = (h * 17 + c.charCodeAt(0)) % 9973;
  return h % 4;
}

/** The avatar color for a name: its device profile color if it has one. */
export function hueFor(username: string): number {
  return listProfiles().find((p) => p.username.toLowerCase() === username.toLowerCase())?.hue ?? profileHue(username);
}
