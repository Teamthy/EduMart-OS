import { describe, expect, it } from "vitest";
import { ApiError, type Pricing, type Wallet } from "@/lib/api/client";
import { formatKobo, formatNaira, formatPoints } from "@/lib/format";
import { nextPath } from "@/lib/next-path";
import { askBeforeSet, askFromRefusal, reachable, sameAsk, shortfall, untilReset } from "@/lib/wallet/cost";
import { entryTitle, signed } from "@/lib/wallet/entries";
import { failureText, outcomeOf, POLL_DELAYS, returnReference } from "@/lib/wallet/poll";
import { requestIds } from "@/lib/wallet/request-id";
import { isWebAddress, pointsFor, readAmount } from "@/lib/wallet/top-up";

const pricing: Pricing = {
  currency: "NGN", pointsPerNaira: 2, topupMinNaira: 200, topupMaxNaira: 20_000, topupPresetsNaira: [200, 500], freeQuestionsPerDay: 20, freeMockExams: 1,
  pointsPerExtraQuestion: 3, pointsPerSittingMock: 50, pointsPerSubjectMock: 20, purchasable: true,
};
const wallet = (patch: Partial<Wallet> = {}): Wallet => ({
  balance: 100, freeQuestionsPerDay: 20, questionsServedToday: 16, freeQuestionsLeftToday: 4, freeMocksLeft: 0, staff: false, resetsAt: "2026-12-25T23:00:00Z", ...patch,
});
const refusal = (code: string, extra: object = {}) => new ApiError(403, { error: { code, message: "No.", requestId: "r", ...extra } });

describe("money and points", () => {
  it("writes them the same way everywhere", () => {
    expect(formatNaira(1500)).toBe("₦1,500");
    expect(formatKobo(20_000)).toBe("₦200");
    expect(formatKobo(20_005)).toBe("₦200.05");
    expect(formatPoints(1)).toBe("1 point");
    expect(formatPoints(0)).toBe("0 points");
    expect(formatPoints(12_000)).toBe("12,000 points");
  });
});

describe("a top-up amount", () => {
  it.each([
    ["200", 200],
    [" ₦1,500 ", 1500],
    ["20000", 20_000],
  ])("reads %j as %d naira", (text, naira) => {
    expect(readAmount(text, pricing)).toEqual({ ok: true, naira });
  });

  it.each([
    ["", "Choose or type an amount."],
    ["abc", "Type a whole number of naira, such as 750."],
    ["200.50", "Type a whole number of naira, such as 750."],
    ["-500", "Type a whole number of naira, such as 750."],
    ["1e3", "Type a whole number of naira, such as 750."],
    ["199", "The smallest top-up is ₦200."],
    ["0", "The smallest top-up is ₦200."],
    ["20001", "The largest top-up is ₦20,000."],
  ])("refuses %j", (text, error) => {
    expect(readAmount(text, pricing)).toEqual({ ok: false, error });
  });

  it("takes the rate from the prices", () => {
    expect(pointsFor(500, pricing)).toBe(1000);
  });

  it("opens only web addresses as a checkout page", () => {
    expect(isWebAddress("https://checkout.paystack.com/abc")).toBe(true);
    expect(isWebAddress("http://localhost:4010/checkout/x")).toBe(true);
    for (const bad of [undefined, "", "javascript:alert(1)", "data:text/html,x", "/wallet", "checkout"]) expect(isWebAddress(bad)).toBe(false);
  });
});

describe("request ids", () => {
  it("keeps one id for the same thing and takes a new one for anything else", () => {
    let n = 0;
    const ids = requestIds(() => `id-${++n}`);
    expect(ids.idFor("200")).toBe("id-1");
    expect(ids.idFor("200")).toBe("id-1");
    expect(ids.idFor("500")).toBe("id-2");
    // Going back to an earlier amount is a new attempt too.
    expect(ids.idFor("200")).toBe("id-3");
    ids.clear();
    expect(ids.idFor("200")).toBe("id-4");
  });
});

describe("asking before points are spent", () => {
  it("reads the price from the API's refusal", () => {
    expect(askFromRefusal(refusal("daily_limit_reached", { costPoints: 10, balancePoints: 3, resetsAt: "2026-12-25T23:00:00Z" }), "practice")).toEqual({
      what: "practice", cost: 10, balance: 3, resetsAt: "2026-12-25T23:00:00Z",
    });
    expect(askFromRefusal(refusal("points_required", { costPoints: 20, balancePoints: 0 }), "mock")).toMatchObject({ what: "mock", cost: 20, balance: 0 });
    expect(askFromRefusal(refusal("insufficient_points", { costPoints: 20, balancePoints: 5 }), "mock")).toMatchObject({ cost: 20, balance: 5 });
  });

  it("does not take any other failure for a price", () => {
    expect(askFromRefusal(refusal("forbidden"), "practice")).toBeNull();
    expect(askFromRefusal(refusal("points_required"), "mock")).toBeNull();
    expect(askFromRefusal(new ApiError(0, undefined), "practice")).toBeNull();
    expect(askFromRefusal(new Error("x"), "practice")).toBeNull();
  });

  it("offers the choice only when some free questions are left but not enough", () => {
    expect(askBeforeSet(wallet(), pricing, 10)).toMatchObject({ cost: 18, balance: 100, choice: { requested: 10, free: 4 } });
    expect(askBeforeSet(wallet(), pricing, 4)).toBeNull();
    expect(askBeforeSet(wallet({ freeQuestionsLeftToday: 0 }), pricing, 10)).toBeNull();
    expect(askBeforeSet(wallet({ staff: true }), pricing, 10)).toBeNull();
    expect(askBeforeSet(wallet(), { pointsPerExtraQuestion: 0 }, 10)).toBeNull();
  });

  it("counts no more questions than the bank holds", () => {
    expect(reachable(10)).toBe(10);
    expect(reachable(10, undefined, 7)).toBe(7);
    expect(reachable(5, 40, 12)).toBe(5);
    expect(reachable(10, 0)).toBe(10);
  });

  it("notices when the price has moved", () => {
    const shown = askBeforeSet(wallet(), pricing, 10);
    expect(sameAsk(shown, askBeforeSet(wallet({ balance: 90 }), pricing, 10))).toBe(true);
    expect(sameAsk(shown, askBeforeSet(wallet({ freeQuestionsLeftToday: 3 }), pricing, 10))).toBe(false);
    expect(sameAsk(shown, null)).toBe(false);
  });

  it("says how many points are missing", () => {
    expect(shortfall({ cost: 20, balance: 5 })).toBe(15);
    expect(shortfall({ cost: 20, balance: 20 })).toBe(0);
  });

  it("says when the free questions return", () => {
    const at = Date.parse("2026-12-25T23:00:00Z");
    expect(untilReset("2026-12-25T23:00:00Z", at - 5 * 3_600_000)).toBe("in about 5 hours");
    expect(untilReset("2026-12-25T23:00:00Z", at - 62 * 60_000)).toBe("in about an hour");
    expect(untilReset("2026-12-25T23:00:00Z", at - 20 * 60_000)).toBe("in 20 minutes");
    expect(untilReset("2026-12-25T23:00:00Z", at + 60_000)).toBe("in a moment");
  });
});

describe("waiting for a payment", () => {
  it("looks for about two minutes and never more often than is useful", () => {
    const total = POLL_DELAYS.reduce((a, b) => a + b, 0);
    expect(total).toBeGreaterThanOrEqual(110_000);
    expect(total).toBeLessThanOrEqual(130_000);
    for (let i = 1; i < POLL_DELAYS.length; i++) expect(POLL_DELAYS[i]).toBeGreaterThanOrEqual(POLL_DELAYS[i - 1]!);
    expect(Math.min(...POLL_DELAYS.slice(3))).toBe(10_000);
  });

  it("counts a payment as paid only on the API's word", () => {
    expect(outcomeOf("success")).toBe("paid");
    expect(outcomeOf("pending")).toBe("waiting");
    expect(outcomeOf("failed")).toBe("not-paid");
    expect(outcomeOf("abandoned")).toBe("not-paid");
    expect(outcomeOf("refunded")).toBe("refunded");
  });

  it("finds the reference Paystack sends", () => {
    expect(returnReference(new URLSearchParams("reference=abc&trxref=abc"))).toBe("abc");
    expect(returnReference(new URLSearchParams("trxref=abc"))).toBe("abc");
    expect(returnReference(new URLSearchParams(""))).toBeNull();
    expect(returnReference(new URLSearchParams(`reference=${"x".repeat(101)}`))).toBeNull();
  });

  it("explains a payment that did not match and keeps bank jargon out", () => {
    expect(failureText("amount_mismatch")).toContain("not the amount");
    expect(failureText("Declined")).toBe("No points were added.");
    expect(failureText(undefined)).toBe("No points were added.");
  });
});

describe("the history", () => {
  const at = "2026-12-20T10:00:00Z";
  it("names each kind of change", () => {
    expect(entryTitle({ kind: "topup", createdAt: at }, null)).toBe("Top-up");
    expect(entryTitle({ kind: "adjustment", createdAt: at }, null)).toBe("Adjustment by Edumart");
    expect(entryTitle({ kind: "refund", createdAt: at }, null)).toBe("Refund");
  });

  it("tells a mock exam from a practice set only when it can", () => {
    const spend = (attemptId: string) => ({ kind: "spend" as const, attemptId, createdAt: at });
    const items = [{ id: "m1", startedAt: "2026-12-19T10:00:00Z" }];
    expect(entryTitle(spend("m1"), { items, complete: true })).toBe("Mock exam");
    expect(entryTitle(spend("p1"), { items, complete: true })).toBe("Practice set");
    expect(entryTitle(spend("p1"), { items: [], complete: true })).toBe("Practice set");
    // The list goes back past this entry, so the exam would be in it.
    expect(entryTitle(spend("p1"), { items, complete: false })).toBe("Practice set");
    expect(entryTitle(spend("p1"), { items: [{ id: "m9", startedAt: "2026-12-21T10:00:00Z" }], complete: false })).toBe("Practice or mock exam");
    expect(entryTitle(spend("p1"), null)).toBe("Practice or mock exam");
  });

  it("signs amounts", () => {
    expect(signed(1500)).toBe("+1,500");
    expect(signed(-20)).toBe("−20");
  });
});

describe("where to go after signing in", () => {
  const origin = "https://edumart.example";
  it("follows only addresses of this site", () => {
    expect(nextPath("?next=%2Fwallet%2Freturn%3Freference%3Dabc", origin)).toBe("/wallet/return?reference=abc");
    expect(nextPath("", origin)).toBe("/home");
    for (const bad of ["https://evil.example/x", "//evil.example", "/\\evil.example", "javascript:alert(1)", "/\t/evil.example", "/.//evil.example", "/x/..//evil.example", "/%2e//evil.example"]) {
      expect(nextPath(`?next=${encodeURIComponent(bad)}`, origin)).toBe("/home");
    }
  });
});
