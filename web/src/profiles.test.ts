import { describe, expect, it } from "vitest";
import { describeDevice, formatMinutes, hueOf, PALETTE } from "./profiles";

describe("profiles helpers", () => {
  it("names devices from the user agent", () => {
    expect(describeDevice("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1")).toBe("Safari on iPhone");
    expect(describeDevice("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0 Safari/537.36 Edg/130.0")).toBe("Edge on Windows");
    expect(describeDevice("Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 Chrome/130.0 Mobile Safari/537.36")).toBe("Chrome on Android");
    expect(describeDevice("")).toBe("Unknown device");
  });
  it("formats minutes", () => {
    expect(formatMinutes(45)).toBe("45 min");
    expect(formatMinutes(60)).toBe("1 h");
    expect(formatMinutes(95)).toBe("1 h 35 min");
  });
  it("wraps colors", () => {
    expect(hueOf(PALETTE.length + 1)).toBe(PALETTE[1]);
    expect(hueOf(-1)).toBe(PALETTE[PALETTE.length - 1]);
  });
});
