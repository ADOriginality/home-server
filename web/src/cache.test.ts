import { beforeEach, describe, expect, it } from "vitest";
import { forgetAll, keep, markPictureSeen, pictureSeen, recall } from "./cache";

describe("page cache", () => {
  beforeEach(forgetAll);
  it("remembers the last answer", async () => {
    expect(recall("home")).toBeUndefined();
    await keep("home", Promise.resolve({ rows: 1 }));
    expect(recall("home")).toEqual({ rows: 1 });
    await keep("home", Promise.resolve({ rows: 2 }));
    expect(recall("home")).toEqual({ rows: 2 });
  });
  it("does not remember a failed request", async () => {
    await keep("t", Promise.reject(new Error("x"))).catch(() => undefined);
    expect(recall("t")).toBeUndefined();
  });
  it("drops the oldest answers and forgets everything on a profile change", async () => {
    for (let i = 0; i < 90; i++) await keep(`k${i}`, Promise.resolve(i));
    expect(recall("k0")).toBeUndefined();
    expect(recall("k89")).toBe(89);
    markPictureSeen("/a.jpg");
    expect(pictureSeen("/a.jpg")).toBe(true);
    forgetAll();
    expect(recall("k89")).toBeUndefined();
    expect(pictureSeen("/a.jpg")).toBe(false);
  });
});
