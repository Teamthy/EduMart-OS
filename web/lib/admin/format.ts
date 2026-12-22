import type { ImportBatch, QuestionStatus } from "./types";

export const STATUS_NAMES: Record<QuestionStatus, string> = { draft: "Draft", in_review: "In review", published: "Published", retired: "Retired" };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Whether text has the shape of an account ID. The API decides whether the account exists. */
export function isAccountId(text: string): boolean {
  return UUID.test(text.trim());
}

/** 0.83 → "83%". An exact match is 100%; anything less never rounds up to it. */
export function similarityPercent(similarity: number): string {
  const pct = similarity >= 1 ? 100 : Math.min(99, Math.round(similarity * 100));
  return `${pct}%`;
}

const dateTime = new Intl.DateTimeFormat("en-NG", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hour12: false });
const dateOnly = new Intl.DateTimeFormat("en-NG", { day: "numeric", month: "short", year: "numeric" });

export function formatDateTime(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : dateTime.format(d);
}

export function formatDate(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : dateOnly.format(d);
}

export const IMPORT_STATUS_NAMES: Record<ImportBatch["status"], string> = {
  uploaded: "Uploaded",
  parsing: "Being checked",
  preview: "Ready to import",
  committing: "Importing",
  committed: "Imported",
  failed: "Failed",
  discarded: "Discarded",
};

/** How many rows a commit would turn into drafts. */
export function importableRows(counts: ImportBatch["counts"], includeDuplicates: boolean): number {
  return counts.valid + (includeDuplicates ? counts.duplicate : 0);
}

/** Share of the needed questions that are published, 0 to 100. */
export function coveragePercent(published: number, needed: number): number {
  if (needed <= 0) return 100;
  return Math.max(0, Math.min(100, Math.round((published / needed) * 100)));
}

/** Coverage rows with the biggest shortfall first; subjects with no format go last. */
export function sortCoverage<T extends { publishedQuestions: number; formatQuestionCount: number; subjectName: string; examCode: string }>(rows: readonly T[]): T[] {
  const gap = (r: T) => Math.max(0, r.formatQuestionCount - r.publishedQuestions);
  return [...rows].sort((a, b) => gap(b) - gap(a) || a.subjectName.localeCompare(b.subjectName) || a.examCode.localeCompare(b.examCode));
}

export type AuditChange = { key: string; before: string; after: string };

function show(value: unknown): string {
  if (value === undefined) return "—";
  if (value === null) return "none";
  if (typeof value === "string") return value === "" ? "(empty)" : value;
  return JSON.stringify(value);
}

/**
 * The keys whose value differs between an audit entry's before and after, as short text. A
 * creation has no before, so every key it set is listed.
 */
export function auditChanges(before: Record<string, unknown> | undefined, after: Record<string, unknown> | undefined): AuditChange[] {
  const keys = [...new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})])];
  const changes: AuditChange[] = [];
  for (const key of keys) {
    const b = before?.[key];
    const a = after?.[key];
    if (JSON.stringify(b) === JSON.stringify(a)) continue;
    changes.push({ key, before: show(b), after: show(a) });
  }
  return changes;
}
