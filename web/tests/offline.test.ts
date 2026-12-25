import "fake-indexeddb/auto";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { countChoices, estimateFor, formatBytes, hasUnsent, isExpired, markSent, nextPart, SYNC_BATCH, titleOf, toSet, waiting, withAnswer, type DownloadContent, type SetRecord } from "@/lib/offline/record";
import * as store from "@/lib/offline/store";

const post = vi.hoisted(() => vi.fn());
vi.mock("@/lib/session", () => ({ api: { POST: post } }));
const { syncNow, waitingCount } = await import("@/lib/offline/sync");

const day = 86_400_000;
const now = Date.now();

function content(id = "d1", questions = 3): DownloadContent {
  const ids = Array.from({ length: questions }, (_, i) => `q${i}`);
  return {
    download: { id, examCode: "utme", subjectSlug: "physics", subjectName: "Physics", questionCount: questions, byteSize: 900, status: "in_progress", createdAt: new Date(now).toISOString(), expiresAt: new Date(now + 30 * day).toISOString() },
    set: {
      id: `set-${id}`,
      status: "in_progress",
      questionCount: questions,
      answeredCount: 0,
      correctCount: 0,
      topics: [{ topicId: "t", name: "Motion", total: questions, answered: 0, correct: 0 }],
      questions: ids.map((q, i) => ({ id: q, position: i + 1, topicId: "t", body: `Secret question ${i}`, options: [{ id: `${q}a`, label: "A", body: "one" }, { id: `${q}b`, label: "B", body: "two" }] })),
    },
    keys: ids.map((q) => ({ questionId: q, correctOptionId: `${q}a`, explanation: "Because." })),
  } as unknown as DownloadContent;
}

const answer = (questionId: string, option = "a") => ({ questionId, optionId: questionId + option, timeSpentMs: 10, answeredAt: new Date(now).toISOString() });

function record(over: Partial<SetRecord> = {}): SetRecord {
  return { id: "d1", userId: "u1", info: content().download, sealed: null, answers: [], finished: false, finishedSent: false, seenAt: now, ...over };
}

describe("a downloaded set", () => {
  it("fills in a result only for answered questions, and counts by topic", () => {
    const set = toSet(content(), { answers: [{ ...answer("q0"), sent: false }, { ...answer("q1", "b"), sent: true }], finished: false });
    expect(set.questions.map((q) => q.result?.isCorrect)).toEqual([true, false, undefined]);
    expect([set.answeredCount, set.correctCount, set.status]).toEqual([2, 1, "in_progress"]);
    expect(set.topics[0]).toMatchObject({ total: 3, answered: 2, correct: 1 });
  });

  it("keeps the first answer to a question and takes none after finishing", () => {
    const once = withAnswer(record(), answer("q0"));
    expect(withAnswer(once, answer("q0", "b"))).toBe(once);
    const done = { ...once, finished: true };
    expect(withAnswer(done, answer("q1"))).toBe(done);
  });

  it("expires on time, and setting the clock back does not extend it", () => {
    const r = record();
    expect(isExpired(r, now)).toBe(false);
    expect(isExpired(r, now + 30 * day)).toBe(true);
    expect(isExpired({ ...r, seenAt: now + 31 * day }, now)).toBe(true);
  });

  it("sends in parts and says finished only with the last", () => {
    let r = record({ finished: true, answers: Array.from({ length: SYNC_BATCH + 5 }, (_, i) => ({ ...answer(`q${i}`), sent: false })) });
    const first = nextPart(r)!;
    expect([first.answers.length, first.finished]).toEqual([SYNC_BATCH, false]);
    r = markSent(r, first);
    expect(waiting(r)).toBe(5);
    const last = nextPart(r)!;
    expect([last.answers.length, last.finished]).toEqual([5, true]);
    r = markSent(r, last);
    expect(hasUnsent(r)).toBe(false);
    expect(nextPart(r)).toBeNull();
  });

  it("sends a finish even when there is no answer left to send", () => {
    expect(nextPart(record({ finished: true }))).toEqual({ downloadId: "d1", answers: [], finished: true });
  });

  it("says sizes and titles in words", () => {
    expect([formatBytes(1_400_000), formatBytes(34_000), formatBytes(12), formatBytes(2.5e9)]).toEqual(["1.4 MB", "34 KB", "1 KB", "2.5 GB"]);
    expect(titleOf({ subjectName: "Physics", examCode: "utme", year: 2024 })).toBe("Physics · UTME 2024");
    expect(titleOf({ subjectName: "Physics", examCode: "utme" })).toBe("Physics · all topics");
    expect(countChoices(600, 500)).toEqual([10, 20, 50, 100, 500]);
    expect(countChoices(10, 500)).toEqual([10]);
    expect(estimateFor({ estimatedBytes: 1000, questionCount: 50 }, 10)).toBe(200);
  });
});

describe("on the phone", () => {
  beforeEach(async () => {
    post.mockReset();
    await store.clearAll();
  });

  it("stores the questions encrypted under a key that cannot be exported", async () => {
    const saved = await store.save("u1", content());
    const raw = (await store.get("d1"))!;
    expect(new TextDecoder().decode(raw.sealed!.data)).not.toContain("Secret question");
    expect(JSON.stringify(raw)).not.toContain("Secret question");
    expect(raw.sealed!.key.extractable).toBe(false);
    expect(await store.unseal(saved.sealed!)).toEqual(content());
  });

  it("shows a student only their own sets", async () => {
    await store.save("u1", content("d1"));
    await store.save("u2", content("d2"));
    expect((await store.listFor("u1")).map((r) => r.id)).toEqual(["d1"]);
  });

  it("drops expired questions but keeps unsent answers until they are sent", async () => {
    await store.save("u1", content("d1"));
    await store.save("u1", content("d2"));
    await store.change("d1", (r) => withAnswer(r, answer("q0")));
    const left = await store.listFor("u1", now + 31 * day);
    expect(left.map((r) => [r.id, r.sealed])).toEqual([["d1", null]]);
    expect(await store.get("d2")).toBeUndefined();
    post.mockResolvedValue({ data: { data: [{ downloadId: "d1", outcome: "saved" }] }, response: new Response() });
    await syncNow("u1");
    expect(await store.get("d1")).toBeUndefined();
  });

  it("keeps answers when a set is downloaded again", async () => {
    await store.save("u1", content());
    await store.change("d1", (r) => withAnswer(r, answer("q0")));
    expect((await store.save("u1", content())).answers).toHaveLength(1);
  });

  it("keeps everything when the server cannot be reached, then sends it once", async () => {
    await store.save("u1", content());
    await store.change("d1", (r) => withAnswer(r, answer("q0")));
    post.mockRejectedValueOnce(new TypeError("offline"));
    await expect(syncNow("u1")).rejects.toThrow();
    expect(await waitingCount("u1")).toBe(1);
    post.mockResolvedValue({ data: { data: [{ downloadId: "d1", outcome: "saved" }] }, response: new Response() });
    await Promise.all([syncNow("u1"), syncNow("u1")]);
    expect(post).toHaveBeenCalledTimes(2);
    expect(await waitingCount("u1")).toBe(0);
    await syncNow("u1");
    expect(post).toHaveBeenCalledTimes(2);
  });

  it("does not lose an answer given while a request is on its way", async () => {
    await store.save("u1", content());
    await store.change("d1", (r) => withAnswer(r, answer("q0")));
    post.mockImplementationOnce(async () => {
      await store.change("d1", (r) => withAnswer(r, answer("q1")));
      return { data: { data: [{ downloadId: "d1", outcome: "saved" }] }, response: new Response() };
    });
    post.mockResolvedValue({ data: { data: [{ downloadId: "d1", outcome: "saved" }] }, response: new Response() });
    await syncNow("u1");
    expect(post.mock.calls.map((c) => c[1].body.attempts[0].answers.map((a: { questionId: string }) => a.questionId))).toEqual([["q0"], ["q1"]]);
    expect(await waitingCount("u1")).toBe(0);
  });

  it("forgets a set the server does not know", async () => {
    await store.save("u1", content());
    await store.change("d1", (r) => withAnswer(r, answer("q0")));
    post.mockResolvedValue({ data: { data: [{ downloadId: "d1", outcome: "not_found" }] }, response: new Response() });
    await syncNow("u1");
    expect(await store.get("d1")).toBeUndefined();
  });
});
