import { describe, expect, it } from "vitest";
import { adjustmentText, NO_PAYMENT_FILTERS, paymentFiltersFromSearch, paymentQuery, readAdjustment, reviewText } from "@/lib/admin/payments";

const ID = "3f2b8c1e-5a4d-4c2b-9e1f-0a1b2c3d4e5f";

describe("payment filters", () => {
  it("come from the address and ignore what makes no sense", () => {
    expect(paymentFiltersFromSearch(new URLSearchParams(`status=failed&needsReview=true&reference=abc&profileId=${ID}`))).toEqual({ status: "failed", needsReview: true, reference: "abc", profileId: ID });
    expect(paymentFiltersFromSearch(new URLSearchParams("status=nope&needsReview=1&profileId=7"))).toEqual(NO_PAYMENT_FILTERS);
  });
  it("send only what is set", () => {
    expect(paymentQuery(NO_PAYMENT_FILTERS)).toEqual({});
    expect(paymentQuery({ ...NO_PAYMENT_FILTERS, needsReview: true, reference: "abc" })).toEqual({ needsReview: true, reference: "abc" });
  });
});

describe("why a payment needs a person", () => {
  it("is said in plain words, and an unknown reason is still shown", () => {
    expect(reviewText("amount_mismatch")).toContain("different amount");
    expect(reviewText("refund.processed")).toContain("refund");
    expect(reviewText("charge.dispute.create")).toContain("disputed");
    expect(reviewText("something_new")).toContain("something_new");
    expect(reviewText(undefined)).not.toContain("undefined");
  });
});

describe("a wallet adjustment", () => {
  it("adds or takes a whole number of points, with a reason", () => {
    expect(readAdjustment({ direction: "add", points: "1,200", note: " Paid by transfer " })).toEqual({ ok: true, deltaPoints: 1200, note: "Paid by transfer" });
    expect(readAdjustment({ direction: "take", points: "50", note: "Refunded" })).toEqual({ ok: true, deltaPoints: -50, note: "Refunded" });
  });
  it.each(["", "0", "-5", "1.5", "ten"])("refuses %j points", (points) => {
    expect(readAdjustment({ direction: "add", points, note: "x" })).toMatchObject({ ok: false, errors: { points: expect.any(String) } });
  });
  it("refuses a missing reason", () => {
    expect(readAdjustment({ direction: "add", points: "5", note: "  " })).toEqual({ ok: false, errors: { note: expect.any(String) } });
  });
  it("names the change", () => {
    expect(adjustmentText(200)).toBe("Add 200 points");
    expect(adjustmentText(-1)).toBe("Take away 1 point");
  });
});
