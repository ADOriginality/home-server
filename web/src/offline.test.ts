import { describe, expect, it } from "vitest";
import { formatBytes, isIOS } from "./offline";

describe("offline helpers", () => {
  it("detects iPhone and iPad (including iPad desktop mode)", () => {
    expect(isIOS("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)", 5)).toBe(true);
    expect(isIOS("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", 5)).toBe(true);
    expect(isIOS("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", 0)).toBe(false);
    expect(isIOS("Mozilla/5.0 (Linux; Android 15; Pixel 9)", 5)).toBe(false);
  });
  it("formats sizes", () => {
    expect(formatBytes(1_400_000_000)).toBe("1.4 GB");
    expect(formatBytes(512_000_000)).toBe("512 MB");
    expect(formatBytes(900)).toBe("1 KB");
  });
});
