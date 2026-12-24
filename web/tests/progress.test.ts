import { describe, expect, it } from "vitest";
import type { Progress } from "@/lib/api/client";
import { accuracyTone, describeNext, describeStreak, percent, weekStrip } from "@/lib/progress";

const topicId = "11111111-1111-4111-8111-111111111111";
const base: Pick<Progress, "next" | "weakTopics" | "totals"> = {
  next: { kind: "start" },
  weakTopics: [],
  totals: { questionsAnswered: 40, correctAnswers: 25, practiceSetsFinished: 4, mockExamsFinished: 0 },
};

describe("percent", () => {
  it("rounds to a whole number and refuses to divide by nothing", () => {
    expect(percent(5, 8)).toBe(63);
    expect(percent(0, 3)).toBe(0);
    expect(percent(0, 0)).toBeNull();
  });
});

describe("describeNext", () => {
  it("sends a running exam and an open set to where they are", () => {
    const mock = describeNext({ ...base, next: { kind: "resume_mock", mockId: "m1" } });
    expect(mock.action).toEqual({ kind: "link", href: "/mock/m1" });
    const set = describeNext({ ...base, next: { kind: "resume_practice", setId: "s1", subjectName: "Physics", count: 1 } });
    expect(set.title).toBe("1 question left");
    expect(set.detail).toContain("Physics");
    expect(set.action).toEqual({ kind: "link", href: "/practice/s1" });
  });

  it("builds a set of missed questions no larger than ten, or than what is waiting", () => {
    const many = describeNext({ ...base, next: { kind: "missed", examCode: "utme", subjectSlug: "chemistry", subjectName: "Chemistry", count: 23 } });
    expect(many.title).toBe("10 questions you missed");
    expect(many.detail).toContain("23 waiting");
    expect(many.action).toEqual({
      kind: "create",
      body: { examCode: "utme", subjectSlug: "chemistry", source: "missed", count: 10 },
      fallback: "/practice?subject=chemistry",
    });
    const few = describeNext({ ...base, next: { kind: "missed", examCode: "utme", subjectSlug: "chemistry", count: 6 } });
    expect(few.title).toBe("6 questions you missed");
    expect(few.action).toMatchObject({ body: { count: 6 } });
  });

  it("names the weakest topic with its score and practises only that topic", () => {
    const card = describeNext({
      ...base,
      next: { kind: "weak_topic", examCode: "utme", subjectSlug: "mathematics", subjectName: "Mathematics", topicId, topicName: "Logarithms" },
      weakTopics: [{ topicId, topicName: "Logarithms", examCode: "utme", subjectSlug: "mathematics", subjectName: "Mathematics", attempted: 8, correct: 3 }],
    });
    expect(card.title).toBe("Logarithms");
    expect(card.detail).toBe("Mathematics. Your lowest topic so far: 38%");
    expect(card.action).toMatchObject({ kind: "create", body: { topicIds: [topicId], source: "bank", count: 10 } });
  });

  it("welcomes a student with no answers, with the subject they chose if they chose one", () => {
    const fresh = { ...base, totals: { ...base.totals, questionsAnswered: 0, correctAnswers: 0 } };
    const blank = describeNext(fresh);
    expect(blank.eyebrow).toBe("Start here");
    expect(blank.title).toBe("Your first 10 questions");
    expect(blank.action).toEqual({ kind: "link", href: "/practice" });
    const chosen = describeNext({ ...fresh, next: { kind: "start", examCode: "utme", subjectSlug: "english-language", subjectName: "Use of English" } });
    expect(chosen.detail).toContain("Use of English");
    expect(chosen.action).toMatchObject({ kind: "create", body: { subjectSlug: "english-language", count: 10 } });
  });

  it("keeps a practised student moving when nothing is weak or waiting", () => {
    const card = describeNext({ ...base, next: { kind: "start", examCode: "utme", subjectSlug: "physics", subjectName: "Physics" } });
    expect(card.eyebrow).toBe("Practise next");
    expect(card.title).toBe("10 questions in Physics");
  });

  it("falls back to the builder if the API sends a kind without what it needs", () => {
    expect(describeNext({ ...base, next: { kind: "weak_topic" } }).action).toEqual({ kind: "link", href: "/practice" });
    expect(describeNext({ ...base, next: { kind: "resume_mock" } }).action).toEqual({ kind: "link", href: "/practice" });
  });
});

describe("weekStrip", () => {
  const activity = Array.from({ length: 14 }, (_, i) => ({
    day: `2026-12-${String(11 + i).padStart(2, "0")}`,
    questionsAnswered: [0, 0, 0, 0, 0, 0, 0, 0, 4, 0, 7, 2, 9, 0][i]!,
  }));

  it("shows the last seven days by weekday, today last", () => {
    const week = weekStrip(activity);
    expect(week.map((d) => d.label)).toEqual(["Fri", "Sat", "Sun", "Mon", "Tue", "Wed", "Thu"]);
    expect(week.map((d) => d.state)).toEqual(["missed", "practised", "missed", "practised", "practised", "practised", "today"]);
    expect(week[6]!.description).toBe("Thu, today, not yet");
    expect(week[1]!.description).toBe("Sat, practised");
  });

  it("marks today as done once something is answered", () => {
    const done = [...activity.slice(0, 13), { day: "2026-12-24", questionsAnswered: 1 }];
    expect(weekStrip(done)[6]).toMatchObject({ state: "today-done", description: "Thu, today, practised" });
  });
});

describe("describeStreak", () => {
  it("nudges without scolding", () => {
    expect(describeStreak({ currentDays: 0, longestDays: 9, answeredToday: 0 })).toEqual({ title: "No streak yet", hint: "Practise today to start one." });
    expect(describeStreak({ currentDays: 5, longestDays: 9, answeredToday: 0 })).toEqual({ title: "5-day streak", hint: "Keep it going today" });
    expect(describeStreak({ currentDays: 1, longestDays: 9, answeredToday: 3 })).toEqual({ title: "1-day streak", hint: "Done for today" });
  });
});

describe("accuracyTone", () => {
  it("is red below half and amber above", () => {
    expect(accuracyTone(49)).toBe("wrong");
    expect(accuracyTone(50)).toBe("notice");
  });
});
