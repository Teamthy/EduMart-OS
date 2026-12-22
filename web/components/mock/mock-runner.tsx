"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Icon, type IconName } from "@/components/icons";
import { RichText } from "@/components/rich-text";
import { ApiError, unwrap, type MockExam, type MockSaveResult } from "@/lib/api/client";
import { answeredCount, flagsKey, parseFlags, readKey, unsentCount, writeKey } from "@/lib/mock/queue";
import { clockOffset } from "@/lib/mock/timer";
import { useAnswerSync, type SaveStatus } from "@/lib/mock/use-answer-sync";
import { api } from "@/lib/session";
import { MockTimer } from "./mock-timer";
import { Modal } from "./modal";
import { QuestionContent } from "./question-content";
import { GridLegend, QuestionGrid } from "./question-grid";
import { SubjectTabs } from "./subject-tabs";

type Props = {
  exam: MockExam;
  /** Server clock minus device clock when the exam was loaded, in milliseconds. */
  initialOffset: number;
  /** The exam is over and scored. */
  onFinished: (exam: MockExam) => void;
};

type Phase = "running" | "submitting" | "time-up";

const STATUS: Record<SaveStatus, { text: string; icon: IconName; tone: string }> = {
  saved: { text: "Saved", icon: "check", tone: "text-correct" },
  saving: { text: "Saving…", icon: "clock", tone: "text-muted" },
  offline: { text: "Offline — answers will be sent when you are back online", icon: "offline", tone: "text-notice" },
  retrying: { text: "Not saved yet — trying again", icon: "warning", tone: "text-wrong" },
};

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

function localStore(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined;
  }
}

function fetchExam(id: string) {
  return unwrap(api.GET("/v1/mock-exams/{mockId}", { params: { path: { mockId: id } } }));
}

/**
 * A running mock exam. Nothing here knows which answers are right: the exam arrives without
 * keys, choices are saved as they are made, and the server alone decides when time is up.
 */
export function MockRunner({ exam, initialOffset, onFinished }: Props) {
  const router = useRouter();
  const questions = exam.questions;
  const sitting = exam.subjects.length > 1;

  const [offset, setOffset] = useState(initialOffset);
  const [phase, setPhase] = useState<Phase>("running");
  const [confirming, setConfirming] = useState(false);
  const [navOpen, setNavOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [flags, setFlags] = useState<Set<string>>(() => new Set(parseFlags(readKey(localStore(), flagsKey(exam.id)))));
  const finished = useRef(false);
  const ended = useRef(false);
  const finish = useCallback(
    (result: MockExam) => {
      if (finished.current) return;
      finished.current = true;
      onFinished(result);
    },
    [onFinished],
  );

  const sync = useAnswerSync({
    examId: exam.id,
    questions,
    onSynced: useCallback((result: MockSaveResult, sentAt: number, receivedAt: number) => setOffset(clockOffset(result.serverTime, sentAt, receivedAt)), []),
    // A refused save means the exam is over: fetch it again, now with its result.
    onEnded: useCallback(() => {
      ended.current = true;
      setPhase("time-up");
      setConfirming(false);
      setNavOpen(false);
      void (async () => {
        for (let attempt = 1; !finished.current; attempt++) {
          try {
            const latest = await fetchExam(exam.id);
            if (latest.status !== "in_progress") return finish(latest);
          } catch {
            // Keep trying: the result exists, we only need to reach it.
          }
          await sleep(Math.min(8000, 1000 * attempt));
        }
      })();
    }, [exam.id, finish]),
    onSignedOut: useCallback(() => router.replace("/sign-in"), [router]),
  });
  const { state, status, select, flush } = sync;

  const [index, setIndex] = useState(() => {
    const first = questions.findIndex((q) => !state.answers[q.id]?.optionId);
    return first === -1 ? 0 : first;
  });
  const question = questions[index]!;
  const subject = exam.subjects.find((s) => s.slug === question.subjectSlug) ?? exam.subjects[0]!;
  const subjectQuestions = useMemo(() => questions.filter((q) => q.subjectSlug === subject.slug), [questions, subject.slug]);
  const number = question.position - subject.firstPosition + 1;
  const passage = useMemo(() => exam.passages.find((p) => p.id === question.passageId), [exam.passages, question.passageId]);
  const chosen = state.answers[question.id]?.optionId ?? null;
  const locked = phase !== "running";
  const total = questions.length;
  const done = answeredCount(state);

  // Time on each question, kept so the server can tell the student later where the time went.
  const shownAt = useRef(0);
  const spent = useRef<Record<string, number> | null>(null);
  const indexRef = useRef(index);
  const lastInSubject = useRef<Record<string, number>>({});
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    shownAt.current = Date.now();
  }, []);
  const timeOn = useCallback(
    (id: string) => {
      // Starts from what was counted before a reload.
      spent.current ??= Object.fromEntries(Object.entries(state.answers).map(([key, a]) => [key, a.spentMs]));
      return (spent.current[id] ?? 0) + (Date.now() - shownAt.current);
    },
    [state.answers],
  );

  const goTo = useCallback(
    (next: number) => {
      if (next < 0 || next >= questions.length) return;
      const leaving = questions[indexRef.current]!;
      const soFar = timeOn(leaving.id);
      spent.current![leaving.id] = soFar;
      lastInSubject.current[questions[next]!.subjectSlug] = next;
      indexRef.current = next;
      setIndex(next);
      shownAt.current = Date.now();
      setNavOpen(false);
      window.scrollTo({ top: 0 });
      // Focus follows the question, so keyboard and screen-reader users are not left behind.
      requestAnimationFrame(() => headingRef.current?.focus());
    },
    [questions, timeOn],
  );

  const pick = useCallback(
    (optionId: string | null) => {
      if (locked) return;
      select(question.id, optionId, timeOn(question.id));
    },
    [locked, question.id, select, timeOn],
  );

  const toggleFlag = useCallback(() => {
    setFlags((current) => {
      const next = new Set(current);
      if (next.has(question.id)) next.delete(question.id);
      else next.add(question.id);
      writeKey(localStore(), flagsKey(exam.id), JSON.stringify([...next]));
      return next;
    });
  }, [exam.id, question.id]);

  // Desktop shortcuts: the option letters choose, N and P move, F flags.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.ctrlKey || event.metaKey || event.altKey || event.repeat || locked) return;
      if (document.querySelector("dialog[open]")) return;
      const target = event.target as HTMLElement | null;
      const typing = target?.isContentEditable || target?.tagName === "TEXTAREA" || target?.tagName === "SELECT" || (target?.tagName === "INPUT" && (target as HTMLInputElement).type !== "radio");
      if (typing) return;
      const key = event.key.toLowerCase();
      const option = question.options.find((o) => o.label.toLowerCase() === key);
      if (option) pick(option.id);
      else if (key === "n") goTo(index + 1);
      else if (key === "p") goTo(index - 1);
      else if (key === "f") toggleFlag();
      else return;
      event.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [goTo, index, locked, pick, question.options, toggleFlag]);

  // The countdown reached zero on this device. The server decides whether time is really up:
  // inputs lock, unsent answers go out, and the exam is read again. If the server still has
  // time on its clock (the two clocks disagreed), the exam carries on from the server's time.
  const expiring = useRef(false);
  const onExpire = useCallback(async () => {
    if (expiring.current || finished.current) return;
    expiring.current = true;
    setPhase("time-up");
    setConfirming(false);
    setNavOpen(false);
    // Unsent answers get a few seconds to go; a request that hangs must not hold up the end.
    await Promise.race([flush(), sleep(4000)]);
    // `waiting` counts readings that found the exam still open with no time left; `failures`
    // counts requests that did not get through.
    for (let waiting = 0, failures = 0; !finished.current; ) {
      try {
        const sentAt = Date.now();
        const latest = await fetchExam(exam.id);
        if (latest.status !== "in_progress") {
          finish(latest);
          break;
        }
        if (latest.remainingSeconds > 0) {
          setOffset(clockOffset(latest.serverTime, sentAt, Date.now()));
          setPhase("running");
          break;
        }
        // The server allows a few seconds for answers already on their way before it closes
        // the exam. After that, ask it outright.
        if (++waiting >= 5) {
          finish(await unwrap(api.POST("/v1/mock-exams/{mockId}/submit", { params: { path: { mockId: exam.id } } })));
          break;
        }
        failures = 0;
        await sleep(1500);
      } catch (err) {
        if (err instanceof ApiError && err.code === "unauthenticated") {
          router.replace("/sign-in");
          break;
        }
        await sleep(Math.min(8000, 1000 * ++failures));
      }
    }
    expiring.current = false;
  }, [exam.id, finish, flush, router]);

  async function submit() {
    setPhase("submitting");
    setError(null);
    try {
      if (!(await flush())) {
        if (finished.current || expiring.current || ended.current) return;
        throw new ApiError(0, undefined);
      }
      finish(await unwrap(api.POST("/v1/mock-exams/{mockId}/submit", { params: { path: { mockId: exam.id } } })));
    } catch (err) {
      const offline = err instanceof ApiError && err.code === "network";
      setError(offline ? "Your answers could not be sent. Check your connection and try again. The clock is still running." : err instanceof Error ? err.message : "Something went wrong.");
      setPhase((p) => (p === "submitting" ? "running" : p));
    }
  }

  const isAnswered = (id: string) => Boolean(state.answers[id]?.optionId);
  const isFlagged = (id: string) => flags.has(id);
  const flagged = flags.has(question.id);
  const unanswered = total - done;
  const info = STATUS[status];

  const grid = (
    <>
      <QuestionGrid questions={subjectQuestions} currentId={question.id} answered={isAnswered} flagged={isFlagged} onPick={(id) => goTo(questions.findIndex((q) => q.id === id))} />
      <GridLegend />
    </>
  );

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="sticky top-0 z-30 bg-ground px-3 py-2 lg:px-6 lg:pt-4">
        <div className="mx-auto flex min-h-14 w-full max-w-[70rem] items-center gap-2 rounded-row bg-ink py-1.5 pr-2 pl-1.5 text-white">
          <Link href="/mocks" aria-label="Leave the exam. Your answers are saved and the clock keeps running." className="grid size-11 shrink-0 place-items-center rounded-full text-white" onClick={() => void flush()}>
            <Icon name="close" size={22} />
          </Link>
          <MockTimer deadlineAt={exam.deadlineAt} offset={offset} onExpire={() => void onExpire()} />
          <p className="ml-auto hidden text-13 text-nav-idle sm:block">
            {done} of {total} answered
          </p>
          <button type="button" className="ml-auto inline-flex min-h-11 items-center rounded-full bg-white px-4.5 text-sm font-semibold text-ink disabled:opacity-55 sm:ml-0" disabled={locked} onClick={() => setConfirming(true)}>
            Submit
          </button>
        </div>
      </header>
      {sitting ? (
        <div className="px-3 pb-1 lg:px-6">
          <div className="mx-auto w-full max-w-[70rem]">
            <SubjectTabs
              subjects={exam.subjects}
              current={subject.slug}
              answered={(slug) => answeredCount(state, questions.filter((q) => q.subjectSlug === slug).map((q) => q.id))}
              onPick={(slug) => goTo(lastInSubject.current[slug] ?? questions.findIndex((q) => q.subjectSlug === slug))}
            />
          </div>
        </div>
      ) : null}

      <main id="main" className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-3.5 px-5 pt-2 lg:grid lg:max-w-[70rem] lg:flex-none lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)] lg:items-start lg:gap-8 lg:px-6 lg:py-6">
        <div className="contents lg:flex lg:min-w-0 lg:flex-col lg:gap-3.5">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            <div className="min-w-0 flex-1">
              <h1 ref={headingRef} tabIndex={-1} className="font-display text-17 leading-snug font-bold outline-none">
                Question {number} of {subject.questionCount}
              </h1>
              {sitting ? null : <p className="truncate text-13 text-muted">{subject.name}</p>}
            </div>
            <button
              type="button"
              aria-pressed={flagged}
              onClick={toggleFlag}
              className={`inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full px-3.5 text-13 font-bold ${flagged ? "bg-notice text-white" : "bg-notice-tint text-notice"}`}
            >
              <Icon name="flag" size={18} filled={flagged} />
              {flagged ? "Flagged" : "Flag for review"}
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            {question.isSample ? <span className="badge">Sample question</span> : null}
            <p className={`flex items-start gap-1.5 text-13 font-semibold ${info.tone}`} aria-live={status === "offline" || status === "retrying" ? "polite" : "off"} data-testid="save-status" data-status={status}>
              <Icon name={info.icon} size={18} strokeWidth={2.5} className="mt-px" />
              {info.text}
            </p>
          </div>

          <QuestionContent question={question} passage={passage} large />

          <fieldset className="min-w-0" disabled={locked}>
            <legend className="sr-only">Choose one answer</legend>
            <div className="space-y-2">
              {question.options.map((o) => {
                const picked = chosen === o.id;
                return (
                  <label
                    key={o.id}
                    className={`flex min-h-12.5 items-center gap-3 rounded-row border px-4 py-1.5 text-15 leading-[1.35] lg:min-h-13.5 lg:gap-3.5 lg:text-base ${
                      picked ? "border-violet bg-lavender-tint ring-1 ring-violet" : "border-border bg-white"
                    } ${locked ? "opacity-70" : "cursor-pointer"}`}
                  >
                    <input type="radio" name={`q-${question.id}`} value={o.id} checked={picked} onChange={() => pick(o.id)} className="sr-only" />
                    <span
                      aria-hidden
                      className={`w-4 shrink-0 text-center font-bold lg:inline-flex lg:h-7 lg:w-auto lg:min-w-7 lg:items-center lg:justify-center lg:rounded-lg lg:border lg:border-b-[3px] lg:border-border lg:bg-white lg:px-2 lg:text-xs lg:text-ink ${
                        picked ? "text-violet" : "text-muted"
                      }`}
                    >
                      {o.label}
                    </span>
                    <span className="sr-only">Option {o.label}:</span>
                    <RichText source={o.body} lang={o.lang ?? question.lang} dir={o.dir ?? question.dir} className="min-w-0 flex-1" />
                  </label>
                );
              })}
            </div>
          </fieldset>

          {chosen && !locked ? (
            <div>
              <button type="button" className="min-h-11 rounded-full px-1 text-13 font-semibold text-violet underline underline-offset-2" onClick={() => pick(null)}>
                Clear my answer
              </button>
            </div>
          ) : null}

          {phase === "time-up" ? (
            <p role="alert" className="alert-info flex items-center gap-3">
              <span aria-hidden className="spinner" />
              Time is up. Submitting your exam…
            </p>
          ) : null}
        </div>

        <aside className="hidden lg:sticky lg:top-24 lg:flex lg:min-w-0 lg:flex-col lg:gap-4" aria-label="Question navigator">
          <div className="card flex flex-col gap-4">
            <h2 className="title-section">{sitting ? subject.name : "Questions"}</h2>
            {grid}
          </div>
          <p className="flex flex-wrap items-center gap-1.5 text-xs text-muted">
            Keys:
            {[...question.options.map((o) => o.label), "N", "P", "F"].map((k) => (
              <kbd key={k} className="inline-flex h-7 min-w-7 items-center justify-center rounded-lg border border-b-[3px] border-border bg-white px-2 font-sans text-xs font-bold text-ink">
                {k}
              </kbd>
            ))}
            <span className="basis-full">Letters choose an answer. N next, P previous, F flag.</span>
          </p>
        </aside>

        <footer className="sticky bottom-0 -mx-5 mt-auto flex gap-2 bg-ground/95 px-5 pt-3 pb-[max(1.25rem,env(safe-area-inset-bottom))] backdrop-blur lg:static lg:col-start-1 lg:mx-0 lg:mt-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
          <button type="button" className="btn-secondary flex-1 px-3" disabled={index === 0} onClick={() => goTo(index - 1)}>
            Previous
          </button>
          <button type="button" className="btn-secondary px-4 lg:hidden" aria-label="All questions" aria-haspopup="dialog" onClick={() => setNavOpen(true)}>
            <Icon name="grid" />
          </button>
          {index === total - 1 ? (
            <button type="button" className="btn-primary flex-1 px-3" disabled={locked} onClick={() => setConfirming(true)}>
              Submit
            </button>
          ) : (
            <button type="button" className="btn-primary flex-1 px-3" onClick={() => goTo(index + 1)}>
              Next
            </button>
          )}
        </footer>
      </main>

      <Modal open={navOpen} onClose={() => setNavOpen(false)} labelledBy="nav-title" sheet>
        <div className="flex max-h-[85dvh] flex-col gap-4 overflow-y-auto p-5 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
          <div className="flex items-center justify-between gap-3">
            <h2 id="nav-title" className="title-section">
              {sitting ? subject.name : "Questions"}
            </h2>
            <button type="button" className="grid size-11 place-items-center rounded-full bg-ground" aria-label="Close" onClick={() => setNavOpen(false)}>
              <Icon name="close" />
            </button>
          </div>
          <p className="-mt-2 text-13 text-muted">
            {done} of {total} answered{flags.size > 0 ? ` · ${flags.size} flagged` : ""}
          </p>
          {navOpen ? grid : null}
        </div>
      </Modal>

      <Modal open={confirming} onClose={() => setConfirming(false)} labelledBy="submit-title" dismissible={phase !== "submitting"}>
        <div className="flex flex-col gap-3 p-5">
          <h2 id="submit-title" className="font-display text-22 leading-tight font-bold">
            Submit your exam?
          </h2>
          <p className="text-15" data-testid="submit-counts">
            {unanswered === 0 ? `You have answered all ${total} questions.` : `You have ${unanswered} unanswered ${unanswered === 1 ? "question" : "questions"}.`}{" "}
            <span className="text-muted">
              {done} of {total} answered.
            </span>
          </p>
          <p className="text-sm text-muted">You cannot change your answers after you submit.</p>
          {unsentCount(state) > 0 && status !== "saving" ? <p className="text-sm font-semibold text-notice">Some answers have not reached us yet. We will send them first.</p> : null}
          {error ? (
            <p role="alert" className="alert-error">
              {error}
            </p>
          ) : null}
          <div className="mt-1 flex flex-col gap-2">
            <button type="button" className="btn-primary" disabled={phase !== "running"} onClick={() => void submit()}>
              {phase === "submitting" ? "Submitting…" : "Submit exam"}
            </button>
            <button type="button" className="btn-secondary" disabled={phase === "submitting"} onClick={() => setConfirming(false)}>
              Keep working
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
