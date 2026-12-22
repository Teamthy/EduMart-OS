// The answers of a running mock exam, as the device holds them. Every change to a question
// raises that question's version by one; the server ignores a save whose version is not newer
// than the one it has, so sending the same answer twice, or two saves arriving out of order,
// does no harm. An answer is "unsent" until the server has confirmed its version.
//
// Everything here is pure: the screen keeps the state, this file says how it changes.

/** One question's answer on the device. `optionId` null means no answer (never given, or cleared). */
export type Entry = { optionId: string | null; version: number; spentMs: number };

export type QueueState = {
  /** The latest choice for every question of the exam. */
  answers: Record<string, Entry>;
  /** The highest version of each question the server has confirmed. */
  confirmed: Record<string, number>;
};

/** What the server said about a question when the exam was loaded. */
export type ServerAnswer = { id: string; selectedOptionId?: string; version: number };

/** One row of PUT /v1/mock-exams/{id}/answers. */
export type OutgoingAnswer = { questionId: string; optionId?: string; version: number; timeSpentMs?: number };

/** What is kept in localStorage: only the questions the student has touched. */
export type Stored = { answers: Record<string, Entry> };

/** Answers sent in one request. Small, so a slow connection is not asked to carry much at once. */
export const BATCH_SIZE = 20;
/** The API's limits (openapi.yaml, MockAnswer). */
export const MAX_VERSION = 1_000_000;
export const MAX_TIME_SPENT_MS = 14_400_000;

/**
 * Starts from the server's answers, then lays the device's kept answers on top wherever they
 * are newer. Those newer ones are unsent, so they go out again after a reload.
 */
export function initQueue(questions: readonly ServerAnswer[], stored?: Stored | null): QueueState {
  const state: QueueState = { answers: {}, confirmed: {} };
  for (const q of questions) {
    state.answers[q.id] = { optionId: q.selectedOptionId ?? null, version: q.version, spentMs: 0 };
    state.confirmed[q.id] = q.version;
    const kept = stored?.answers[q.id];
    if (!kept) continue;
    if (kept.version > q.version) state.answers[q.id] = { ...kept };
    else state.answers[q.id]!.spentMs = kept.spentMs;
  }
  return state;
}

/** Chooses an option (or clears the answer with null). Choosing the same option again changes nothing. */
export function choose(state: QueueState, questionId: string, optionId: string | null, spentMs = 0): QueueState {
  const current = state.answers[questionId];
  if (!current || current.optionId === optionId || current.version >= MAX_VERSION) return state;
  const entry: Entry = { optionId, version: current.version + 1, spentMs: Math.max(current.spentMs, clampSpent(spentMs)) };
  return { ...state, answers: { ...state.answers, [questionId]: entry } };
}

function clampSpent(ms: number): number {
  return Number.isFinite(ms) ? Math.min(Math.max(0, Math.round(ms)), MAX_TIME_SPENT_MS) : 0;
}

function isUnsent(state: QueueState, id: string): boolean {
  return state.answers[id]!.version > (state.confirmed[id] ?? 0);
}

/** Every answer the server has not confirmed yet. */
export function unsent(state: QueueState): OutgoingAnswer[] {
  const out: OutgoingAnswer[] = [];
  for (const id of Object.keys(state.answers)) {
    if (!isUnsent(state, id)) continue;
    const a = state.answers[id]!;
    const row: OutgoingAnswer = { questionId: id, version: a.version };
    if (a.optionId !== null) row.optionId = a.optionId;
    if (a.spentMs > 0) row.timeSpentMs = a.spentMs;
    out.push(row);
  }
  return out;
}

export function unsentCount(state: QueueState): number {
  let n = 0;
  for (const id of Object.keys(state.answers)) if (isUnsent(state, id)) n++;
  return n;
}

/** The next request's worth of unsent answers. */
export function nextBatch(state: QueueState, size = BATCH_SIZE): OutgoingAnswer[] {
  return unsent(state).slice(0, size);
}

/**
 * Records that the server took a batch. An answer changed again while the request was on its
 * way has a higher version than the one confirmed, so it stays unsent.
 */
export function confirm(state: QueueState, batch: readonly OutgoingAnswer[]): QueueState {
  const confirmed = { ...state.confirmed };
  for (const row of batch) {
    if (row.questionId in state.answers) confirmed[row.questionId] = Math.max(confirmed[row.questionId] ?? 0, row.version);
  }
  return { ...state, confirmed };
}

export function answeredCount(state: QueueState, questionIds?: readonly string[]): number {
  let n = 0;
  for (const id of questionIds ?? Object.keys(state.answers)) if (state.answers[id]?.optionId) n++;
  return n;
}

/** How long to wait before try number `attempt` (1, 2, 3…) after a failed save: 1 s doubling to 30 s. */
export function backoffMs(attempt: number): number {
  return Math.min(30_000, 1000 * 2 ** Math.max(0, Math.min(attempt, 10) - 1));
}

// --- Keeping answers across a reload -------------------------------------------------------

// Keys start with "edumart-" so that signing out removes them with everything else (lib/auth).
export const answersKey = (examId: string) => `edumart-mock-answers-${examId}`;
export const flagsKey = (examId: string) => `edumart-mock-flags-${examId}`;

/** Only what the student has touched is kept; untouched questions carry nothing worth keeping. */
export function toStored(state: QueueState): Stored {
  const answers: Record<string, Entry> = {};
  for (const [id, a] of Object.entries(state.answers)) {
    if (a.version > 0) answers[id] = a;
  }
  return { answers };
}

/** Reads what was kept, ignoring anything that is not the shape we wrote. */
export function parseStored(raw: string | null): Stored | null {
  if (!raw) return null;
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof value !== "object" || value === null) return null;
  const source = (value as { answers?: unknown }).answers;
  if (typeof source !== "object" || source === null) return null;
  const answers: Record<string, Entry> = {};
  for (const [id, entry] of Object.entries(source as Record<string, unknown>)) {
    if (typeof entry !== "object" || entry === null) continue;
    const e = entry as Partial<Entry>;
    const optionOk = e.optionId === null || typeof e.optionId === "string";
    if (!optionOk || !Number.isInteger(e.version) || (e.version as number) < 1 || (e.version as number) > MAX_VERSION) continue;
    answers[id] = { optionId: e.optionId as string | null, version: e.version as number, spentMs: clampSpent(Number(e.spentMs ?? 0)) };
  }
  return { answers };
}

export function parseFlags(raw: string | null): string[] {
  if (!raw) return [];
  try {
    const value: unknown = JSON.parse(raw);
    return Array.isArray(value) ? value.filter((v): v is string => typeof v === "string") : [];
  } catch {
    return [];
  }
}

type KeyValue = Pick<Storage, "getItem" | "setItem" | "removeItem">;

/** Storage can be missing or full (private windows, old phones). The exam carries on without it. */
export function readKey(storage: KeyValue | undefined, key: string): string | null {
  try {
    return storage?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

export function writeKey(storage: KeyValue | undefined, key: string, value: string): boolean {
  try {
    storage?.setItem(key, value);
    return storage !== undefined;
  } catch {
    return false;
  }
}

export function removeKey(storage: KeyValue | undefined, key: string): void {
  try {
    storage?.removeItem(key);
  } catch {
    // Nothing to do: the key is harmless once the exam is over.
  }
}
