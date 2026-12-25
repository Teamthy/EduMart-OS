import type { components } from "@/lib/api/schema";
import type { PracticeSet } from "@/lib/api/client";

// What a phone keeps of a downloaded set, and how it changes. Everything here is pure: the
// storage is in store.ts and the network in sync.ts.

export type DownloadContent = components["schemas"]["DownloadContent"];
export type DownloadInfo = components["schemas"]["Download"];
export type DownloadOption = components["schemas"]["DownloadOption"];
export type DownloadList = components["schemas"]["DownloadList"];
export type OfflineAttempt = components["schemas"]["OfflineAttempt"];

export type LocalAnswer = { questionId: string; optionId: string; timeSpentMs: number; answeredAt: string; sent: boolean };

/** The questions and answers, encrypted. The key cannot be read out of the browser. */
export type Sealed = { key: CryptoKey; iv: Uint8Array<ArrayBuffer>; data: ArrayBuffer };

export type SetRecord = {
  id: string;
  /** Whose it is: a phone may be shared, and only this student is shown it. */
  userId: string;
  info: DownloadInfo;
  /** Null once the questions are removed or expired while answers are still to be sent. */
  sealed: Sealed | null;
  answers: LocalAnswer[];
  finished: boolean;
  finishedSent: boolean;
  /** The latest time seen while using it, so setting the clock back does not extend it. */
  seenAt: number;
};

/** Answers in one request. The API takes at most 100. */
export const SYNC_BATCH = 50;

export function isExpired(record: Pick<SetRecord, "info" | "seenAt">, now: number): boolean {
  return Math.max(now, record.seenAt) >= Date.parse(record.info.expiresAt);
}

/** How many answers the server does not have yet. */
export function waiting(record: SetRecord): number {
  return record.answers.filter((a) => !a.sent).length;
}

export function hasUnsent(record: SetRecord): boolean {
  return waiting(record) > 0 || (record.finished && !record.finishedSent);
}

/** The first answer to a question stands, as it does on the server. */
export function withAnswer(record: SetRecord, answer: Omit<LocalAnswer, "sent">): SetRecord {
  if (record.finished || record.answers.some((a) => a.questionId === answer.questionId)) return record;
  return { ...record, answers: [...record.answers, { ...answer, sent: false }] };
}

/** The next request for a set, or null when the server has everything. */
export function nextPart(record: SetRecord): OfflineAttempt | null {
  if (!hasUnsent(record)) return null;
  const unsent = record.answers.filter((a) => !a.sent);
  const part = unsent.slice(0, SYNC_BATCH);
  return {
    downloadId: record.id,
    answers: part.map(({ questionId, optionId, timeSpentMs, answeredAt }) => ({ questionId, optionId, timeSpentMs, answeredAt })),
    // Said only with the last part: the server takes no more answers after it.
    finished: record.finished && part.length === unsent.length,
  };
}

/** Marks what a saved request carried. Answers given while it was on its way stay unsent. */
export function markSent(record: SetRecord, part: OfflineAttempt): SetRecord {
  const ids = new Set(part.answers.map((a) => a.questionId));
  return {
    ...record,
    answers: record.answers.map((a) => (ids.has(a.questionId) ? { ...a, sent: true } : a)),
    finishedSent: record.finishedSent || part.finished,
  };
}

/** The set as the practice screen shows it: a question's answer is filled in once it is answered. */
export function toSet(content: DownloadContent, record: Pick<SetRecord, "answers" | "finished">): PracticeSet {
  const keys = new Map(content.keys.map((k) => [k.questionId, k]));
  const chosen = new Map(record.answers.map((a) => [a.questionId, a.optionId]));
  const topics = new Map(content.set.topics.map((t) => [t.topicId, { ...t, total: 0, answered: 0, correct: 0 }]));
  let answered = 0;
  let correct = 0;
  const questions = content.set.questions.map((q) => {
    const key = keys.get(q.id);
    const optionId = chosen.get(q.id);
    // Answers the server already had when the set was downloaded come with it.
    const result =
      q.result ?? (key && optionId ? { selectedOptionId: optionId, isCorrect: optionId === key.correctOptionId, correctOptionId: key.correctOptionId, explanation: key.explanation } : undefined);
    const topic = topics.get(q.topicId);
    if (topic) topic.total++;
    if (result) {
      answered++;
      if (topic) topic.answered++;
      if (result.isCorrect) {
        correct++;
        if (topic) topic.correct++;
      }
    }
    return result ? { ...q, result } : q;
  });
  return {
    ...content.set,
    questions,
    topics: [...topics.values()],
    answeredCount: answered,
    correctCount: correct,
    status: record.finished || content.set.status !== "in_progress" ? "submitted" : "in_progress",
  };
}

/** "Physics · UTME 2024" for a year's paper, "Chemistry · all topics" for a whole subject. */
export function titleOf(d: Pick<DownloadOption, "subjectName" | "examCode" | "year">): string {
  return d.year ? `${d.subjectName} · ${d.examCode.toUpperCase()} ${d.year}` : `${d.subjectName} · all topics`;
}

/** The sizes offered for a download: a few small ones, then all there is. */
export function countChoices(available: number, max: number): number[] {
  const all = Math.min(available, max);
  return [...[10, 20, 50, 100].filter((n) => n < all), all];
}

export function estimateFor(option: Pick<DownloadOption, "estimatedBytes" | "questionCount">, count: number): number {
  return Math.round((option.estimatedBytes / Math.max(1, option.questionCount)) * count);
}

/** "0.9 MB", "34 KB". */
export function formatBytes(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e5) return `${(bytes / 1e6).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1000))} KB`;
}

export function daysLeft(expiresAt: string, now: number): string {
  const days = Math.ceil((Date.parse(expiresAt) - now) / 86_400_000);
  return days <= 1 ? "last day" : `${days} days left`;
}
