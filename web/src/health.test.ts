import { describe, expect, it } from "vitest";
import { formatUptime } from "./health";

describe("formatUptime", () => {
  it.each([
    [0, "0s"],
    [59, "59s"],
    [61, "1m 1s"],
    [3725, "1h 2m"],
    [90061, "1d 1h"],
    [-5, "0s"],
  ])("%d seconds -> %s", (input, expected) => {
    expect(formatUptime(input)).toBe(expected);
  });
});
