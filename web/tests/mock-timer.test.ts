import { describe, expect, it } from "vitest";
import { announcement, clockOffset, formatCountdown, formatLength, formatTimeUsed, isWarning, remainingMs } from "@/lib/mock/timer";

const T = Date.parse("2026-12-22T10:00:00Z");

describe("clockOffset", () => {
  it.each([
    ["clocks agree", "2026-12-22T10:00:00Z", T, T, 0],
    ["device is 5 minutes slow", "2026-12-22T10:05:00Z", T, T, 300_000],
    ["device is an hour fast", "2026-12-22T09:00:00Z", T, T, -3_600_000],
    ["the reply took 2 s: the middle of the trip is used", "2026-12-22T10:00:01Z", T, T + 2000, 0],
    ["a reply that seems to arrive before it left is treated as instant", "2026-12-22T10:00:00Z", T, T - 500, 0],
    ["an unreadable server time changes nothing", "not a time", T, T, 0],
  ])("%s", (_name, serverTime, sentAt, receivedAt, offset) => {
    expect(clockOffset(serverTime, sentAt, receivedAt)).toBe(offset);
  });
});

describe("remainingMs", () => {
  const deadline = "2026-12-22T10:27:00Z";
  it.each([
    ["at the start", 0, T, 27 * 60_000],
    ["ten minutes in", 0, T + 600_000, 17 * 60_000],
    ["a device clock an hour fast is corrected by the offset", -3_600_000, T + 3_600_000, 27 * 60_000],
    ["a device clock set back does not buy time", 3_600_000, T - 3_600_000, 27 * 60_000],
    ["past the deadline it stays at zero", 0, T + 28 * 60_000, 0],
  ])("%s", (_name, offset, now, left) => {
    expect(remainingMs(deadline, offset, now)).toBe(left);
  });

  it("is zero for an unreadable deadline", () => {
    expect(remainingMs("nonsense", 0, T)).toBe(0);
  });
});

describe("formatCountdown", () => {
  it.each([
    [0, "00:00"],
    [-5, "00:00"],
    [1, "00:01"],
    [999, "00:01"],
    [59_000, "00:59"],
    [60_000, "01:00"],
    [26 * 60_000 + 40_000, "26:40"],
    [3_599_001, "1:00:00"],
    [3_600_000, "1:00:00"],
    [6_138_000, "1:42:18"],
    [7_200_000, "2:00:00"],
  ])("%d ms is %s", (ms, text) => {
    expect(formatCountdown(ms)).toBe(text);
  });
});

describe("isWarning", () => {
  it("starts at exactly five minutes", () => {
    expect(isWarning(300_001)).toBe(false);
    expect(isWarning(300_000)).toBe(true);
    expect(isWarning(0)).toBe(true);
  });
});

describe("announcement", () => {
  it.each([
    ["nothing far from a mark", 600_000, 599_000, null],
    ["crossing five minutes", 300_500, 299_900, "5 minutes left."],
    ["landing exactly on five minutes", 300_250, 300_000, "5 minutes left."],
    ["nothing a second later", 299_900, 298_900, null],
    ["crossing one minute", 60_200, 59_950, "1 minute left."],
    ["a jump over both marks says the nearer one", 400_000, 30_000, "1 minute left."],
    ["time going up after a re-sync says nothing", 200_000, 400_000, null],
    ["reaching zero says nothing", 500, 0, null],
  ])("%s", (_name, before, after, text) => {
    expect(announcement(before, after)).toBe(text);
  });

  it("speaks twice in a whole countdown, not every second", () => {
    let spoken = 0;
    for (let ms = 10 * 60_000; ms > 0; ms -= 250) if (announcement(ms, ms - 250)) spoken++;
    expect(spoken).toBe(2);
  });
});

describe("formatTimeUsed and formatLength", () => {
  it.each([
    [0, "0 s"],
    [45, "45 s"],
    [60, "1 min"],
    [1600, "26 min 40 s"],
    [3600, "1 h"],
    [4335, "1 h 12 min"],
  ])("%d s used is %s", (seconds, text) => {
    expect(formatTimeUsed(seconds)).toBe(text);
  });

  it.each([
    [7200, "2 hours"],
    [3600, "1 hour"],
    [5400, "1 h 30 min"],
    [1620, "27 minutes"],
    [60, "1 minute"],
    [1600, "26 min 40 s"],
  ])("an exam of %d s lasts %s", (seconds, text) => {
    expect(formatLength(seconds)).toBe(text);
  });
});
