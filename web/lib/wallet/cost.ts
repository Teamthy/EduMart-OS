import { ApiError, type Pricing, type Wallet } from "@/lib/api/client";

// The API decides what anything costs and refuses to charge unless asked. These helpers turn its
// answers, and the prices it publishes, into what the student is asked before a point is spent.

export type What = "practice" | "mock";

export type PointsAsk = {
  what: What;
  cost: number;
  balance: number;
  /** When the next free questions arrive, where that is what ran out. */
  resetsAt?: string;
  /** Set when some free questions are left: the student may take those instead of paying. */
  choice?: { requested: number; free: number };
};

/** The API's refusal to spend points unasked, or to spend points the student does not have. */
export function askFromRefusal(err: unknown, what: What): PointsAsk | null {
  if (!(err instanceof ApiError)) return null;
  if (err.code !== "daily_limit_reached" && err.code !== "points_required" && err.code !== "insufficient_points") return null;
  if (err.costPoints === undefined || err.balancePoints === undefined) return null;
  return { what, cost: err.costPoints, balance: err.balancePoints, resetsAt: err.resetsAt };
}

/**
 * What to ask before a practice set is requested. The API cuts a set to the free questions left
 * without a word, so when only some are left the student chooses first. Null means there is
 * nothing to ask yet: all of it is free, or none is and the API's refusal carries the price.
 */
export function askBeforeSet(wallet: Wallet, pricing: Pick<Pricing, "pointsPerExtraQuestion">, requested: number): PointsAsk | null {
  const free = wallet.freeQuestionsLeftToday;
  if (wallet.staff || pricing.pointsPerExtraQuestion === 0 || free <= 0 || free >= requested) return null;
  return {
    what: "practice",
    cost: (requested - free) * pricing.pointsPerExtraQuestion,
    balance: wallet.balance,
    resetsAt: wallet.resetsAt,
    choice: { requested, free },
  };
}

/** How many questions a request can really bring: no more than the bank holds for the choice made. */
export function reachable(count: number, ...available: (number | undefined)[]): number {
  return Math.min(count, ...available.filter((n): n is number => n !== undefined && n > 0));
}

/** How many points are missing. Zero when the balance covers the cost. */
export function shortfall(ask: Pick<PointsAsk, "cost" | "balance">): number {
  return Math.max(0, ask.cost - ask.balance);
}

/** Whether a fresh look at the wallet still says what the student was shown. */
export function sameAsk(a: PointsAsk | null, b: PointsAsk | null): boolean {
  return a?.cost === b?.cost && a?.choice?.free === b?.choice?.free && a?.choice?.requested === b?.choice?.requested;
}

/** "in about 5 hours". The free questions come back at midnight in Nigeria. */
export function untilReset(resetsAt: string, now: number = Date.now()): string {
  const minutes = Math.round((Date.parse(resetsAt) - now) / 60_000);
  if (!Number.isFinite(minutes) || minutes <= 1) return "in a moment";
  if (minutes < 60) return `in ${minutes} minutes`;
  const hours = Math.round(minutes / 60);
  return hours === 1 ? "in about an hour" : `in about ${hours} hours`;
}
