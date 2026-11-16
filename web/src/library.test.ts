import { describe, expect, it } from "vitest";
import { describeScan, showSize, titleLabel, type Job } from "./library";

const job = (over: Partial<Job>): Job => ({
  id: 1,
  type: "scan",
  status: "done",
  payload: { found: 12, added: 3, changed: 0, renamed: 1, removed: 0, unplaced: 0, probe_errors: 0, duration_ms: 1530 },
  created_at: "2026-11-16T00:00:00Z",
  ...over,
});

describe("library helpers", () => {
  it("labels titles with and without a year", () => {
    expect(titleLabel({ name: "Up", year: 2009 })).toBe("Up (2009)");
    expect(titleLabel({ name: "Home Videos" })).toBe("Home Videos");
  });

  it("pluralizes show sizes", () => {
    expect(showSize({ seasons: 1, episodes: 1 })).toBe("1 season, 1 episode");
    expect(showSize({ seasons: 2, episodes: 13 })).toBe("2 seasons, 13 episodes");
  });

  it("describes scans", () => {
    expect(describeScan(null, false)).toBe("Not scanned yet.");
    expect(describeScan(null, true)).toBe("Scanning the drive now...");
    expect(describeScan(job({}), false)).toBe("Last scan: 12 video files, 3 new, 1 moved in 1.5s.");
    expect(describeScan(job({ payload: { found: 2, added: 0, changed: 0, renamed: 0, removed: 0, unplaced: 0, probe_errors: 0, duration_ms: 40 } }), false)).toBe(
      "Last scan: 2 video files in under a second.",
    );
    expect(describeScan(job({ status: "failed", error: "disk gone" }), false)).toBe("Last scan failed: disk gone");
  });
});
