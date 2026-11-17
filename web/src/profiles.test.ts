import { describe, expect, it } from "vitest";
import { forgetProfile, listProfiles, profileHue, rememberProfile } from "./profiles";

const memory = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe("device profiles", () => {
  it("remembers the most recent first, without duplicates", () => {
    const s = memory();
    rememberProfile({ username: "anthony" }, s);
    rememberProfile({ username: "kiddo", kids: true }, s);
    rememberProfile({ username: "Anthony" }, s);
    expect(listProfiles(s).map((p) => [p.username, p.kids])).toEqual([
      ["Anthony", false],
      ["kiddo", true],
    ]);
    const [a, k] = listProfiles(s);
    expect(a.hue).not.toBe(k.hue);
    forgetProfile("KIDDO", s);
    expect(listProfiles(s).map((p) => p.username)).toEqual(["Anthony"]);
  });
  it("ignores junk and keeps colors stable", () => {
    const s = memory();
    s.setItem("driveflix.profiles", '[{"username":""},{"x":1},"nope",{"username":"mom"}]');
    expect(listProfiles(s).map((p) => p.username)).toEqual(["mom"]);
    s.setItem("driveflix.profiles", "{broken");
    expect(listProfiles(s)).toEqual([]);
    expect(profileHue("mom")).toBe(profileHue("MOM"));
  });
});

describe("profile colors", () => {
  it("never repeats a color on one device", () => {
    const s = memory();
    for (const n of ["a", "b", "c", "d", "e", "f"]) rememberProfile({ username: n }, s);
    const hues = listProfiles(s).map((p) => p.hue);
    expect(new Set(hues).size).toBe(hues.length);
  });
});
