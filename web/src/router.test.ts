import { describe, expect, it } from "vitest";
import { pageMotion } from "./router";

describe("pageMotion", () => {
  it("slides tabs in from the side they sit on", () => {
    expect(pageMotion("/", "/shows")).toBe("right");
    expect(pageMotion("/movies", "/shows")).toBe("left");
    expect(pageMotion("/mylist", "/")).toBe("left");
    expect(pageMotion("/shows", "/videos?category=History")).toBe("right");
  });
  it("opens a title and settles when leaving it", () => {
    expect(pageMotion("/", "/title/4")).toBe("open");
    expect(pageMotion("/title/4", "/shows")).toBe("close");
    expect(pageMotion("/title/4", "/title/9", true)).toBe("close");
  });
  it("fades for everything else", () => {
    expect(pageMotion("/", "/admin")).toBe("fade");
    expect(pageMotion("/", "/")).toBe("fade");
  });
});
