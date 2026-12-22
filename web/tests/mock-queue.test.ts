import { describe, expect, it } from "vitest";
import {
  answeredCount,
  answersKey,
  backoffMs,
  BATCH_SIZE,
  choose,
  confirm,
  flagsKey,
  initQueue,
  MAX_TIME_SPENT_MS,
  nextBatch,
  parseFlags,
  parseStored,
  readKey,
  removeKey,
  toStored,
  unsent,
  unsentCount,
  writeKey,
  type QueueState,
} from "@/lib/mock/queue";

const fresh = () =>
  initQueue([
    { id: "q1", version: 0 },
    { id: "q2", version: 0 },
    { id: "q3", selectedOptionId: "c", version: 4 },
  ]);

describe("initQueue", () => {
  it("starts from the server's answers with nothing unsent", () => {
    const s = fresh();
    expect(s.answers.q3).toEqual({ optionId: "c", version: 4, spentMs: 0 });
    expect(s.answers.q1).toEqual({ optionId: null, version: 0, spentMs: 0 });
    expect(unsent(s)).toEqual([]);
    expect(answeredCount(s)).toBe(1);
  });

  it.each([
    ["a newer kept answer wins and is unsent", { q1: { optionId: "a", version: 2, spentMs: 900 } }, "a", 2, 1],
    ["a kept answer the server already has changes nothing", { q3: { optionId: "c", version: 4, spentMs: 0 } }, null, 0, 0],
    ["an older kept answer loses to the server", { q3: { optionId: "a", version: 3, spentMs: 0 } }, null, 0, 0],
    ["a kept clear (no option) that is newer is sent too", { q3: { optionId: null, version: 5, spentMs: 0 } }, null, 0, 1],
    ["answers for questions not in this exam are dropped", { zz: { optionId: "a", version: 9, spentMs: 0 } }, null, 0, 0],
  ])("%s", (_name, kept, q1Option, q1Version, pending) => {
    const s = initQueue(
      [
        { id: "q1", version: 0 },
        { id: "q3", selectedOptionId: "c", version: 4 },
      ],
      { answers: kept },
    );
    expect(s.answers.q1!.optionId).toBe(q1Option);
    expect(s.answers.q1!.version).toBe(q1Version);
    expect(unsentCount(s)).toBe(pending);
    expect(Object.keys(s.answers)).toEqual(["q1", "q3"]);
  });
});

describe("choose", () => {
  it("raises the version by one for every change, starting from the server's", () => {
    let s = fresh();
    s = choose(s, "q1", "a");
    expect(s.answers.q1).toMatchObject({ optionId: "a", version: 1 });
    s = choose(s, "q1", "b");
    expect(s.answers.q1).toMatchObject({ optionId: "b", version: 2 });
    s = choose(s, "q3", "d");
    expect(s.answers.q3).toMatchObject({ optionId: "d", version: 5 });
  });

  it("does nothing when the same option is chosen again, or the question is unknown", () => {
    const s = choose(fresh(), "q1", "a");
    expect(choose(s, "q1", "a")).toBe(s);
    expect(choose(s, "nope", "a")).toBe(s);
    expect(choose(s, "q2", null)).toBe(s);
  });

  it("clears an answer with null, as a new version without an option", () => {
    const s = choose(fresh(), "q3", null);
    expect(unsent(s)).toEqual([{ questionId: "q3", version: 5 }]);
    expect(answeredCount(s)).toBe(0);
  });

  it("keeps the longest time spent and stays inside the API's limit", () => {
    let s = choose(fresh(), "q1", "a", 5000);
    s = choose(s, "q1", "b", 3000);
    expect(s.answers.q1!.spentMs).toBe(5000);
    s = choose(s, "q1", "c", 99_999_999);
    expect(s.answers.q1!.spentMs).toBe(MAX_TIME_SPENT_MS);
    expect(unsent(s)[0]).toEqual({ questionId: "q1", optionId: "c", version: 3, timeSpentMs: MAX_TIME_SPENT_MS });
  });

  it("does not change the state it was given", () => {
    const before = fresh();
    const copy = JSON.stringify(before);
    choose(before, "q1", "a");
    expect(JSON.stringify(before)).toBe(copy);
  });
});

describe("sending and confirming", () => {
  it("sends only the latest version of each changed question", () => {
    let s = fresh();
    s = choose(choose(choose(s, "q1", "a"), "q1", "b"), "q2", "a");
    expect(unsent(s)).toEqual([
      { questionId: "q1", optionId: "b", version: 2 },
      { questionId: "q2", optionId: "a", version: 1 },
    ]);
  });

  it("a confirmed batch is no longer unsent", () => {
    let s = choose(choose(fresh(), "q1", "a"), "q2", "b");
    s = confirm(s, nextBatch(s));
    expect(unsent(s)).toEqual([]);
  });

  it("an answer changed while its save was on the way stays unsent", () => {
    let s = choose(fresh(), "q1", "a");
    const onTheWay = nextBatch(s);
    s = choose(s, "q1", "b");
    s = confirm(s, onTheWay);
    expect(unsent(s)).toEqual([{ questionId: "q1", optionId: "b", version: 2 }]);
    s = confirm(s, nextBatch(s));
    expect(unsentCount(s)).toBe(0);
  });

  it("a late confirmation of an old batch does not undo a newer one", () => {
    let s = choose(fresh(), "q1", "a");
    const first = nextBatch(s);
    s = choose(s, "q1", "b");
    const second = nextBatch(s);
    s = confirm(confirm(s, second), first);
    expect(s.confirmed.q1).toBe(2);
    expect(unsentCount(s)).toBe(0);
  });

  it("a failed save changes nothing, so the same batch goes again", () => {
    const s = choose(fresh(), "q1", "a");
    expect(nextBatch(s)).toEqual(nextBatch(s));
  });

  it("sends in small batches until nothing is left", () => {
    let s: QueueState = initQueue(Array.from({ length: 45 }, (_, i) => ({ id: `q${i}`, version: 0 })));
    for (let i = 0; i < 45; i++) s = choose(s, `q${i}`, "a");
    const sizes: number[] = [];
    for (let batch = nextBatch(s); batch.length > 0; batch = nextBatch(s)) {
      sizes.push(batch.length);
      s = confirm(s, batch);
    }
    expect(sizes).toEqual([BATCH_SIZE, BATCH_SIZE, 5]);
  });

  it("counts answers for some questions only", () => {
    const s = choose(fresh(), "q1", "a");
    expect(answeredCount(s)).toBe(2);
    expect(answeredCount(s, ["q1", "q2"])).toBe(1);
    expect(answeredCount(s, ["missing"])).toBe(0);
  });
});

describe("backoffMs", () => {
  it.each([
    [1, 1000],
    [2, 2000],
    [3, 4000],
    [5, 16_000],
    [6, 30_000],
    [50, 30_000],
    [0, 1000],
  ])("try %d waits %d ms", (attempt, ms) => {
    expect(backoffMs(attempt)).toBe(ms);
  });
});

describe("keeping answers across a reload", () => {
  it("a reload loses nothing: unsent answers come back unsent", () => {
    let s = choose(choose(fresh(), "q1", "a", 1200), "q2", "b");
    s = confirm(s, [{ questionId: "q2", optionId: "b", version: 1 }]);
    const kept = parseStored(JSON.stringify(toStored(s)));
    // The server only knows about q2.
    const again = initQueue(
      [
        { id: "q1", version: 0 },
        { id: "q2", selectedOptionId: "b", version: 1 },
        { id: "q3", selectedOptionId: "c", version: 4 },
      ],
      kept,
    );
    expect(unsent(again)).toEqual([{ questionId: "q1", optionId: "a", version: 1, timeSpentMs: 1200 }]);
    expect(answeredCount(again)).toBe(3);
  });

  it("keeps only the questions that were touched", () => {
    expect(Object.keys(toStored(choose(fresh(), "q1", "a")).answers)).toEqual(["q1", "q3"]);
  });

  it.each([
    ["nothing", null],
    ["not JSON", "{oops"],
    ["a number", "5"],
    ["no answers", "{}"],
    ["answers is a string", '{"answers":"x"}'],
  ])("reads %s as nothing kept", (_name, raw) => {
    expect(parseStored(raw)).toBeNull();
  });

  it("drops entries that are not the shape it wrote", () => {
    const raw = JSON.stringify({
      answers: {
        ok: { optionId: "a", version: 2, spentMs: 10 },
        cleared: { optionId: null, version: 3 },
        noVersion: { optionId: "a" },
        zero: { optionId: "a", version: 0 },
        huge: { optionId: "a", version: 2_000_000 },
        fraction: { optionId: "a", version: 1.5 },
        badOption: { optionId: 7, version: 1 },
        text: "hello",
      },
    });
    expect(parseStored(raw)).toEqual({
      answers: { ok: { optionId: "a", version: 2, spentMs: 10 }, cleared: { optionId: null, version: 3, spentMs: 0 } },
    });
  });

  it("reads flags, ignoring anything odd", () => {
    expect(parseFlags('["q1","q2"]')).toEqual(["q1", "q2"]);
    expect(parseFlags('["q1",3,null]')).toEqual(["q1"]);
    expect(parseFlags('{"a":1}')).toEqual([]);
    expect(parseFlags("nope")).toEqual([]);
    expect(parseFlags(null)).toEqual([]);
  });

  it("names its keys so that signing out removes them", () => {
    expect(answersKey("abc")).toBe("edumart-mock-answers-abc");
    expect(flagsKey("abc")).toBe("edumart-mock-flags-abc");
  });

  it("carries on when storage is missing or refuses", () => {
    const broken = {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("full");
      },
      removeItem: () => {
        throw new Error("denied");
      },
    };
    expect(readKey(broken, "k")).toBeNull();
    expect(writeKey(broken, "k", "v")).toBe(false);
    expect(() => removeKey(broken, "k")).not.toThrow();
    expect(readKey(undefined, "k")).toBeNull();
    expect(writeKey(undefined, "k", "v")).toBe(false);

    const map = new Map<string, string>();
    const working = { getItem: (k: string) => map.get(k) ?? null, setItem: (k: string, v: string) => void map.set(k, v), removeItem: (k: string) => void map.delete(k) };
    expect(writeKey(working, "k", "v")).toBe(true);
    expect(readKey(working, "k")).toBe("v");
    removeKey(working, "k");
    expect(readKey(working, "k")).toBeNull();
  });
});
