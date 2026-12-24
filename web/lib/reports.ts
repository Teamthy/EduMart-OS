import type { ReportReason, ReportStatus } from "@/lib/api/client";

/** What a student can say is wrong with a question, in the order the form lists them. */
export const REPORT_REASONS: { value: ReportReason; label: string }[] = [
  { value: "wrong_answer", label: "The marked answer is wrong" },
  { value: "unclear", label: "The question is unclear" },
  { value: "typo", label: "There is a typing mistake" },
  { value: "bad_explanation", label: "The explanation is wrong or does not help" },
  { value: "other", label: "Something else" },
];

export const NOTE_MAX = 500;

export function reasonLabel(reason: ReportReason): string {
  return REPORT_REASONS.find((r) => r.value === reason)?.label ?? reason;
}

export const REPORT_STATUS_NAMES: Record<ReportStatus, string> = { open: "Waiting for an answer", resolved: "Fixed", rejected: "No change needed" };

export const REPORT_STATUS_TONE: Record<ReportStatus, string> = {
  open: "bg-notice-tint text-notice",
  resolved: "bg-correct-tint text-correct",
  rejected: "bg-track text-ink",
};

/** Why a report cannot be sent yet, or null when it can. "Something else" needs words. */
export function reportProblem(reason: ReportReason | null, note: string): string | null {
  if (!reason) return "Choose what is wrong.";
  if (reason === "other" && !note.trim()) return "Tell us what is wrong.";
  if (note.trim().length > NOTE_MAX) return `Keep the note under ${NOTE_MAX} characters.`;
  return null;
}

const EXCERPT_LENGTH = 160;

/**
 * The start of a question, as the API cuts it, made safe to typeset: a formula the cut left
 * open is dropped rather than shown as source, and a cut is marked with an ellipsis.
 */
export function tidyExcerpt(excerpt: string): string {
  let dollars = 0;
  let lastDollar = -1;
  for (let i = 0; i < excerpt.length; i++) {
    if (excerpt[i] === "\\") i++;
    else if (excerpt[i] === "$") {
      dollars++;
      lastDollar = i;
    }
  }
  const openFormula = dollars % 2 === 1;
  const text = openFormula ? excerpt.slice(0, lastDollar) : excerpt;
  return openFormula || excerpt.length >= EXCERPT_LENGTH ? `${text.trimEnd()}…` : text;
}
