import type { PaymentStatus } from "@/lib/api/client";

/**
 * How long to wait before each look at a payment that is not settled yet, in milliseconds. The
 * first looks are close together because Paystack's own message usually arrives within seconds;
 * after that there is no use in asking more often than the API asks Paystack (every 10 seconds).
 */
export const POLL_DELAYS: readonly number[] = [2_000, 3_000, 5_000, ...Array.from({ length: 11 }, () => 10_000)];

export type Outcome = "waiting" | "paid" | "not-paid" | "refunded";

/** What a payment's status means to the person who made it. Only the API's word counts. */
export function outcomeOf(status: PaymentStatus): Outcome {
  switch (status) {
    case "success":
      return "paid";
    case "refunded":
      return "refunded";
    case "failed":
    case "abandoned":
      return "not-paid";
    default:
      return "waiting";
  }
}

/** The reference Paystack adds to the address it sends the student back to. */
export function returnReference(params: Pick<URLSearchParams, "get">): string | null {
  const reference = (params.get("reference") ?? params.get("trxref") ?? "").trim();
  return reference && reference.length <= 100 ? reference : null;
}

/** Why a payment did not go through, where there is something the student can use. */
export function failureText(reason: string | undefined): string {
  if (reason === "amount_mismatch" || reason === "currency_mismatch") return "The amount Paystack received is not the amount of this top-up. We are looking into it.";
  if (reason === "reversed") return "Paystack returned the money. We are looking into it.";
  return "No points were added.";
}
