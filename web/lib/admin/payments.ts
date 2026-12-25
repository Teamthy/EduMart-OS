import type { PaymentStatus } from "@/lib/api/client";
import { formatPoints } from "@/lib/format";
import { isAccountId } from "./format";

export const PAYMENT_STATUSES: PaymentStatus[] = ["pending", "success", "failed", "abandoned", "refunded"];
export const PAYMENT_STATUS_NAMES: Record<PaymentStatus, string> = { pending: "Not paid yet", success: "Paid", failed: "Failed", abandoned: "Never paid", refunded: "Refunded" };

/** Why a payment is waiting for a person, in plain words. An unknown reason is shown as it came. */
export function reviewText(reason: string | undefined): string {
  if (!reason) return "Someone has to look at this payment.";
  if (reason === "amount_mismatch") return "Paystack received a different amount from the one Edumart asked for. No points were added.";
  if (reason === "currency_mismatch") return "Paystack received another currency than naira. No points were added.";
  if (reason === "paid_without_account") return "It was paid, but the account had been deleted. No points were added.";
  if (reason === "paid_without_points") return "It was paid, but the payment carried no points to add.";
  if (reason === "reversed") return "Paystack returned the money before it was counted. No points were added.";
  if (reason.startsWith("refund.")) return "Paystack reported a refund. Points are not taken back by themselves: adjust the wallet if they should be.";
  if (reason.startsWith("charge.dispute")) return "The payer disputed this payment with their bank. Answer the dispute in the Paystack dashboard.";
  return `Someone has to look at this payment (${reason}).`;
}

export type PaymentFilters = { status: PaymentStatus | ""; needsReview: boolean; reference: string; profileId: string };
export const NO_PAYMENT_FILTERS: PaymentFilters = { status: "", needsReview: false, reference: "", profileId: "" };

export function paymentFiltersFromSearch(params: Pick<URLSearchParams, "get">): PaymentFilters {
  const status = params.get("status") as PaymentStatus | null;
  const profileId = params.get("profileId") ?? "";
  return {
    status: status && PAYMENT_STATUSES.includes(status) ? status : "",
    needsReview: params.get("needsReview") === "true",
    reference: (params.get("reference") ?? "").trim().slice(0, 100),
    profileId: isAccountId(profileId) ? profileId.toLowerCase() : "",
  };
}

/** The filters as the API's query, leaving out what is not set. */
export function paymentQuery(f: PaymentFilters) {
  return {
    ...(f.status ? { status: f.status } : {}),
    ...(f.needsReview ? { needsReview: true } : {}),
    ...(f.reference ? { reference: f.reference } : {}),
    ...(f.profileId ? { profileId: f.profileId } : {}),
  };
}

export type Adjustment = { direction: "add" | "take"; points: string; note: string };
export type AdjustmentErrors = { points?: string; note?: string };

/** Reads the adjustment form. The API checks it again and has the last word on the limits. */
export function readAdjustment(form: Adjustment): { ok: true; deltaPoints: number; note: string } | { ok: false; errors: AdjustmentErrors } {
  const digits = form.points.replace(/[,\s]/g, "");
  const note = form.note.trim();
  const errors: AdjustmentErrors = {};
  if (!/^\d+$/.test(digits) || Number(digits) === 0) errors.points = "Type a whole number of points, 1 or more.";
  if (!note) errors.note = "Say why. The note is kept in the ledger and the audit log.";
  if (errors.points || errors.note) return { ok: false, errors };
  return { ok: true, deltaPoints: form.direction === "add" ? Number(digits) : -Number(digits), note };
}

/** "Add 200 points", "Take away 1 point". */
export function adjustmentText(deltaPoints: number): string {
  return `${deltaPoints < 0 ? "Take away" : "Add"} ${formatPoints(Math.abs(deltaPoints))}`;
}
