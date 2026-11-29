import { describe, expect, it } from "vitest";
import { clampSeek, onEndedAction, tapZone, detectCaps, formatTime, fraction, keyAction, loadPrefs, pickSource, pickSubtitle, savePrefs, shouldSave, showNextCard } from "./player";
import { matchPath } from "./router";

describe("player helpers", () => {
  it("formats times", () => {
    expect(formatTime(0)).toBe("0:00");
    expect(formatTime(65.9)).toBe("1:05");
    expect(formatTime(3723)).toBe("1:02:03");
    expect(formatTime(NaN)).toBe("0:00");
  });

  it("saves progress every 10 seconds and not before playback", () => {
    expect(shouldSave(null, 0)).toBe(false);
    expect(shouldSave(null, 3)).toBe(true);
    expect(shouldSave(100, 105)).toBe(false);
    expect(shouldSave(100, 110)).toBe(true);
    expect(shouldSave(100, 40)).toBe(true); // seeking back
  });

  it("shows the next episode card in the last 20 seconds", () => {
    expect(showNextCard(1785, 1800, true)).toBe(true);
    expect(showNextCard(1700, 1800, true)).toBe(false);
    expect(showNextCard(1785, 1800, false)).toBe(false);
    expect(showNextCard(5, 20, true)).toBe(false); // tiny clips
  });

  it("clamps watched fractions", () => {
    expect(fraction(50, 100)).toBe(0.5);
    expect(fraction(150, 100)).toBe(1);
    expect(fraction(10, 0)).toBe(0);
    expect(fraction(undefined, 100)).toBe(0);
  });

  it("detects codecs from canPlayType", () => {
    const iPhone = (t: string) => (t.includes("hvc1") || t.includes("ac-3") || t.includes("ec-3") ? "probably" : "");
    expect(detectCaps(iPhone, true, false)).toBe("h264,aac,mp3,hevc,ac3,eac3,hls");
    const firefox = (t: string) => (t.includes("vp9") || t.includes("opus") ? "probably" : "");
    expect(detectCaps(firefox, false, true)).toBe("h264,aac,mp3,vp9,opus,hls");
  });

  it("maps keyboard shortcuts", () => {
    expect(keyAction(" ")).toBe("toggle");
    expect(keyAction("ArrowLeft")).toBe("back10");
    expect(keyAction("f")).toBe("fullscreen");
    expect(keyAction("m")).toBe("mute");
    expect(keyAction("c")).toBe("captions");
    expect(keyAction("x")).toBe(null);
  });
});

describe("router", () => {
  it("matches patterns", () => {
    expect(matchPath("/title/:id", "/title/42")).toEqual({ id: "42" });
    expect(matchPath("/title/:id", "/title/42/x")).toBe(null);
    expect(matchPath("/movies", "/movies")).toEqual({});
    expect(matchPath("/watch/:file", "/movies")).toBe(null);
    expect(matchPath("/", "/")).toEqual({});
  });
});

describe("player preferences", () => {
  const memory = () => {
    const m = new Map<string, string>();
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
  };

  it("remembers volume and subtitles, ignoring junk", () => {
    const store = memory();
    expect(loadPrefs(store)).toEqual({ volume: 1, muted: false, subtitles: "off", quality: "auto", autoplay: true });
    savePrefs({ volume: 0.4 }, store);
    savePrefs({ subtitles: "en" }, store);
    expect(loadPrefs(store)).toEqual({ volume: 0.4, muted: false, subtitles: "en", quality: "auto", autoplay: true });
    store.setItem("driveflix.player", "{not json");
    expect(loadPrefs(store).volume).toBe(1);
    store.setItem("driveflix.player", JSON.stringify({ volume: 7, muted: "yes" }));
    expect(loadPrefs(store)).toEqual({ volume: 1, muted: false, subtitles: "off", quality: "auto", autoplay: true });
  });

  it("works when storage throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(loadPrefs(broken).volume).toBe(1);
    expect(() => savePrefs({ volume: 0.2 }, broken)).not.toThrow();
  });

  it("picks the remembered subtitle language", () => {
    const subs = [
      { id: "x0", language: "en", forced: true },
      { id: "x1", language: "en" },
      { id: "e2", language: "es" },
    ];
    expect(pickSubtitle(subs, "en")).toBe("x1");
    expect(pickSubtitle(subs, "es")).toBe("e2");
    expect(pickSubtitle(subs, "fr")).toBe("x0");
    expect(pickSubtitle(subs, "off")).toBe("x0");
    expect(pickSubtitle([{ id: "x0", language: "en" }], "off")).toBe("off");
  });
});

describe("data saver", () => {
  const both = { url: "/full", saver_url: "/small", at_home: true };
  it("saves data away from home and on mobile data", () => {
    expect(pickSource(both, "auto")).toEqual({ url: "/full", saver: false });
    expect(pickSource({ ...both, at_home: false }, "auto")).toEqual({ url: "/small", saver: true });
    expect(pickSource(both, "auto", { type: "cellular" }).saver).toBe(true);
    expect(pickSource(both, "auto", { saveData: true }).saver).toBe(true);
  });
  it("respects a manual choice and missing copies", () => {
    expect(pickSource({ ...both, at_home: false }, "original").url).toBe("/full");
    expect(pickSource(both, "saver").url).toBe("/small");
    expect(pickSource({ url: "/full", at_home: false }, "saver")).toEqual({ url: "/full", saver: false });
    expect(pickSource({ saver_url: "/small", at_home: true }, "original")).toEqual({ url: "/small", saver: true });
  });
});

describe("player behavior helpers", () => {
  it("leaves browser shortcuts alone", () => {
    expect(keyAction("f")).toBe("fullscreen");
    expect(keyAction("f", { ctrlKey: true })).toBeNull();
    expect(keyAction("l", { metaKey: true })).toBeNull();
  });
  it("decides what happens when a video ends", () => {
    const base = { hasNext: true, autoplay: true, autoCount: 0, sleepAtEnd: false };
    expect(onEndedAction(base)).toBe("next");
    expect(onEndedAction({ ...base, autoCount: 3 })).toBe("ask");
    expect(onEndedAction({ ...base, autoplay: false })).toBe("stop");
    expect(onEndedAction({ ...base, sleepAtEnd: true })).toBe("stop");
    expect(onEndedAction({ ...base, hasNext: false })).toBe("stop");
  });
  it("keeps resume inside the video and maps double taps", () => {
    expect(clampSeek(500, 100)).toBe(97);
    expect(clampSeek(40, 100)).toBe(40);
    expect(clampSeek(40, 0)).toBe(40);
    expect(tapZone(10, 300)).toBe("back");
    expect(tapZone(290, 300)).toBe("forward");
    expect(tapZone(150, 300)).toBe("middle");
  });
});
