import type { NextStep, PracticeSetCreate, Progress } from "@/lib/api/client";

// What the dashboard shows is decided by the API (GET /v1/me/progress). This file only turns
// that answer into words, links and the shape of the week strip.

/** A whole-number percentage, or null when there is nothing to divide by. */
export function percent(correct: number, attempted: number): number | null {
  if (attempted <= 0) return null;
  return Math.round((correct / attempted) * 100);
}

/** How many questions a suggested set asks for. */
export const SUGGESTED_SET_SIZE = 10;

export type NextAction =
  /** Go to something that already exists. */
  | { kind: "link"; href: string }
  /** Build a practice set, then open it. `fallback` is where to go if that fails. */
  | { kind: "create"; body: Omit<PracticeSetCreate, "clientRequestId">; fallback: string };

export type NextCard = {
  eyebrow: string;
  title: string;
  detail: string;
  button: string;
  action: NextAction;
};

/** The words and the action for the one suggestion the API chose. */
export function describeNext(progress: Pick<Progress, "next" | "weakTopics" | "totals">): NextCard {
  const next: NextStep = progress.next;
  const builder = next.subjectSlug ? `/practice?subject=${encodeURIComponent(next.subjectSlug)}` : "/practice";

  if (next.kind === "resume_mock" && next.mockId) {
    return {
      eyebrow: "Mock exam",
      title: "Continue your mock exam",
      detail: "The clock is still running.",
      button: "Continue",
      action: { kind: "link", href: `/mock/${next.mockId}` },
    };
  }
  if (next.kind === "resume_practice" && next.setId) {
    const left = next.count ?? 0;
    return {
      eyebrow: "Carry on",
      title: left === 1 ? "1 question left" : `${left} questions left`,
      detail: next.subjectName ? `${next.subjectName}. Pick up where you stopped.` : "Pick up where you stopped.",
      button: "Continue",
      action: { kind: "link", href: `/practice/${next.setId}` },
    };
  }
  if (next.kind === "missed" && next.examCode && next.subjectSlug) {
    const waiting = next.count ?? 0;
    const count = Math.min(waiting, SUGGESTED_SET_SIZE);
    return {
      eyebrow: "Practise next",
      title: `${count} questions you missed`,
      detail: `${next.subjectName ?? "This subject"}: ${waiting} waiting. A question leaves the list once you get it right twice in a row.`,
      button: "Start practice",
      action: { kind: "create", body: { examCode: next.examCode, subjectSlug: next.subjectSlug, source: "missed", count }, fallback: builder },
    };
  }
  if (next.kind === "weak_topic" && next.examCode && next.subjectSlug && next.topicId) {
    const topic = progress.weakTopics.find((t) => t.topicId === next.topicId);
    const score = topic ? percent(topic.correct, topic.attempted) : null;
    const lowest = score === null ? "Your lowest topic so far" : `Your lowest topic so far: ${score}%`;
    return {
      eyebrow: "Practise next",
      title: next.topicName ?? "Your weakest topic",
      detail: next.subjectName ? `${next.subjectName}. ${lowest}` : lowest,
      button: "Start practice",
      action: {
        kind: "create",
        body: { examCode: next.examCode, subjectSlug: next.subjectSlug, source: "bank", topicIds: [next.topicId], count: SUGGESTED_SET_SIZE },
        fallback: builder,
      },
    };
  }
  // "start": with a subject when the student chose some at setup, otherwise the builder.
  const first = progress.totals.questionsAnswered === 0;
  const action: NextAction =
    next.examCode && next.subjectSlug
      ? { kind: "create", body: { examCode: next.examCode, subjectSlug: next.subjectSlug, source: "bank", count: SUGGESTED_SET_SIZE }, fallback: builder }
      : { kind: "link", href: "/practice" };
  if (first) {
    return {
      eyebrow: "Start here",
      title: `Your first ${SUGGESTED_SET_SIZE} questions`,
      detail: next.subjectName ? `${next.subjectName}. We use your answers to find your weak topics.` : "We use your answers to find your weak topics.",
      button: "Start practice",
      action,
    };
  }
  return {
    eyebrow: "Practise next",
    title: next.subjectName ? `${SUGGESTED_SET_SIZE} questions in ${next.subjectName}` : `${SUGGESTED_SET_SIZE} more questions`,
    detail: "Nothing is waiting to be finished and no topic is weak. Keep going.",
    button: "Start practice",
    action,
  };
}

export type WeekDay = {
  /** "Thu" */
  label: string;
  /** For screen readers: "Thu, practised" */
  description: string;
  state: "practised" | "missed" | "today" | "today-done";
};

const weekday = new Intl.DateTimeFormat("en-NG", { weekday: "short", timeZone: "UTC" });

/** The last seven days of the API's activity list, today last. */
export function weekStrip(activity: Progress["activity"]): WeekDay[] {
  const week = activity.slice(-7);
  return week.map((d, i) => {
    const label = weekday.format(new Date(`${d.day}T00:00:00Z`));
    const done = d.questionsAnswered > 0;
    if (i === week.length - 1) {
      return { label, state: done ? "today-done" : "today", description: `${label}, today, ${done ? "practised" : "not yet"}` };
    }
    return { label, state: done ? "practised" : "missed", description: `${label}, ${done ? "practised" : "no practice"}` };
  });
}

/** The streak's heading and the nudge beside it. */
export function describeStreak(streak: Progress["streak"]): { title: string; hint: string } {
  if (streak.currentDays === 0) return { title: "No streak yet", hint: "Practise today to start one." };
  const title = `${streak.currentDays}-day streak`;
  return { title, hint: streak.answeredToday > 0 ? "Done for today" : "Keep it going today" };
}

/** Below half is shown as wrong, the rest of the weak range as a warning. Never colour alone: the number is always printed. */
export function accuracyTone(score: number): "wrong" | "notice" {
  return score < 50 ? "wrong" : "notice";
}
