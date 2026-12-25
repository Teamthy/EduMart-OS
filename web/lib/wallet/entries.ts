import type { WalletEntry } from "@/lib/api/client";

/** The student's mock exams as far back as they were loaded, newest first. */
export type KnownMocks = { items: { id: string; startedAt: string }[]; complete: boolean };

/**
 * What a ledger entry was for, in plain words. The API says that points were spent and on which
 * attempt, not whether that was a practice set or a mock exam, so the student's own list of mock
 * exams tells them apart. Where that list cannot say, neither does the text.
 */
export function entryTitle(entry: Pick<WalletEntry, "kind" | "attemptId" | "createdAt">, mocks: KnownMocks | null): string {
  switch (entry.kind) {
    case "topup":
      return "Top-up";
    case "adjustment":
      return "Adjustment by Edumart";
    case "refund":
      return "Refund";
    case "spend": {
      if (!mocks || !entry.attemptId) return "Practice or mock exam";
      if (mocks.items.some((m) => m.id === entry.attemptId)) return "Mock exam";
      const oldest = mocks.items.at(-1);
      const covered = mocks.complete || (oldest !== undefined && Date.parse(entry.createdAt) > Date.parse(oldest.startedAt));
      return covered ? "Practice set" : "Practice or mock exam";
    }
  }
}

const whole = new Intl.NumberFormat("en-NG");

/** 200 → "+200", -10 → "−10", with a real minus sign. */
export function signed(delta: number): string {
  return `${delta < 0 ? "−" : "+"}${whole.format(Math.abs(delta))}`;
}
