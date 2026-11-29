import { describe, expect, it } from "vitest";
import { buildNumber, noteLines, restartStep } from "./update";

describe("buildNumber", () => {
  it("reads the build from a version", () => {
    expect(buildNumber("0.0.57+abc1234")).toBe(57);
    expect(buildNumber("0.0.0-dev")).toBe(0);
    expect(buildNumber("dev")).toBe(0);
  });
});

describe("noteLines", () => {
  it("keeps headings and items, drops the title and markup", () => {
    const lines = noteLines("## What changed since build-56\n\n### Updates from the **Admin** page\n\n- Press `Update now`.\n\nPlain line");
    expect(lines).toEqual([
      { kind: "heading", text: "Updates from the Admin page" },
      { kind: "item", text: "Press Update now." },
      { kind: "text", text: "Plain line" },
    ]);
  });
});

describe("restartStep", () => {
  it("waits while the server is away or still the old one", () => {
    expect(restartStep("", 57, false)).toBe("wait");
    expect(restartStep("0.0.56+a", 57, false)).toBe("wait");
  });
  it("finishes when the new version answers", () => {
    expect(restartStep("0.0.57+b", 57, true)).toBe("done");
  });
  it("notices the old version coming back", () => {
    expect(restartStep("0.0.56+a", 57, true)).toBe("went_back");
  });
});
