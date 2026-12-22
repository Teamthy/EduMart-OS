import { describe, expect, it } from "vitest";
import { examYearOptions, formatDuration } from "@/lib/format";
import { tint } from "@/lib/tint";

describe("formatDuration", () => {
  it.each([
    [7200, "2 hours"],
    [5400, "1 hour 30 minutes"],
    [3600, "1 hour"],
    [3000, "50 minutes"],
    [60, "1 minute"],
    [0, "0 minutes"],
  ])("%d seconds is %s", (seconds, text) => {
    expect(formatDuration(seconds)).toBe(text);
  });
});

describe("examYearOptions", () => {
  it("offers this year and the next three", () => {
    expect(examYearOptions(new Date("2026-12-22T00:00:00Z"))).toEqual([2026, 2027, 2028, 2029]);
  });
});

describe("tint", () => {
  it("cycles and never returns undefined", () => {
    expect(tint(0)).toBe(tint(5));
    expect(tint(123)).toMatch(/^bg-/);
  });
});
