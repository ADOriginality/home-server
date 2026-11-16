import { describe, expect, it } from "vitest";
import { formatCountdown, secondsUntil } from "./auth";

describe("lockout countdown", () => {
  it("counts seconds until a time", () => {
    const now = Date.parse("2026-11-16T12:00:00Z");
    expect(secondsUntil("2026-11-16T12:15:00Z", now)).toBe(900);
    expect(secondsUntil("2026-11-16T11:00:00Z", now)).toBe(0);
    expect(secondsUntil(undefined, now)).toBe(0);
    expect(secondsUntil("garbage", now)).toBe(0);
  });
  it("formats countdowns", () => {
    expect(formatCountdown(0)).toBe("0:00");
    expect(formatCountdown(65)).toBe("1:05");
    expect(formatCountdown(900)).toBe("15:00");
    expect(formatCountdown(3725)).toBe("1:02:05");
  });
});
