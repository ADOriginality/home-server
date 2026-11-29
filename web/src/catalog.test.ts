import { describe, expect, it } from "vitest";
import { browseDefaults, tidyVideoName } from "./catalog";

describe("tidyVideoName", () => {
  it("drops the number a file name starts with", () => {
    expect(tidyVideoName("001 - Sharpening a chisel")).toBe("Sharpening a chisel");
    expect(tidyVideoName("12. Dovetails")).toBe("Dovetails");
    expect(tidyVideoName("#3) Glue ups")).toBe("Glue ups");
  });
  it("leaves real names alone", () => {
    expect(tidyVideoName("Day 1 - Invite")).toBe("Day 1 - Invite");
    expect(tidyVideoName("1917")).toBe("1917");
    expect(tidyVideoName("2001 - A Space Odyssey")).toBe("2001 - A Space Odyssey");
    expect(tidyVideoName("7")).toBe("7");
  });
});

describe("browseDefaults", () => {
  it("asks for the long list only for videos", () => {
    expect(browseDefaults("video").limit).toBe(200);
    expect(browseDefaults("movie").limit).toBeUndefined();
  });
});
