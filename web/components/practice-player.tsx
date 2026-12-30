"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "@/components/icons";
import { RichText } from "@/components/rich-text";
import { ApiError, unwrap, type PracticeAnswerResult, type PracticeQuestion, type PracticeSet } from "@/lib/api/client";
import { publicConfig } from "@/lib/config";
import { api } from "@/lib/session";

// Needed only after an answer, and only with a connection. If it cannot be fetched the set goes on
// without it.
const ReportProblem = dynamic(() =>
  import("@/components/report-problem").then(
    (m) => m.ReportProblem,
    () => () => null,
  ),
);

/** Where answers go. Online that is the API; a downloaded set marks them on the phone. */
export type AnswerSource = {
  answer: (questionId: string, optionId: string, timeSpentMs: number) => Promise<PracticeAnswerResult>;
  finish: () => Promise<PracticeSet>;
};

type Props = {
  initial: PracticeSet;
  signedIn: boolean;
  /** Set for a downloaded set. Saving and reporting questions need a connection, so they are left out. */
  offline?: AnswerSource & { onExit: () => void };
};

function online(setId: string): AnswerSource {
  const params = { path: { setId } };
  return {
    answer: (questionId, optionId, timeSpentMs) => unwrap(api.POST("/v1/practice-sets/{setId}/answers", { params, body: { questionId, optionId, timeSpentMs } })),
    finish: () => unwrap(api.POST("/v1/practice-sets/{setId}/finish", { params })),
  };
}

function firstUnanswered(set: PracticeSet): number {
  const i = set.questions.findIndex((q) => !q.result);
  return i === -1 ? set.questions.length - 1 : i;
}

export function PracticePlayer({ initial, signedIn, offline }: Props) {
  const source = offline ?? online(initial.id);
  const connected = signedIn && !offline;
  const [set, setSet] = useState(initial);
  const [index, setIndex] = useState(() => firstUnanswered(initial));
  const [choice, setChoice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [reviewing, setReviewing] = useState(false);
  const shownAt = useRef(Date.now());
  const headingRef = useRef<HTMLHeadingElement>(null);

  const question = set.questions[index]!;
  const passage = useMemo(() => set.passages.find((p) => p.id === question.passageId), [set.passages, question.passageId]);
  const finished = set.status !== "in_progress";
  const isLast = index === set.questions.length - 1;

  // Moving to another question resets the choice and the clock, and moves focus to the new
  // question so keyboard and screen-reader users are not left at the bottom of the page.
  const goTo = useCallback((next: number) => {
    setIndex(next);
    setChoice(null);
    setError(null);
    shownAt.current = Date.now();
    window.scrollTo({ top: 0 });
    requestAnimationFrame(() => headingRef.current?.focus());
  }, []);

  const patchQuestion = (id: string, patch: Partial<PracticeQuestion>) =>
    setSet((s) => ({ ...s, questions: s.questions.map((q) => (q.id === id ? { ...q, ...patch } : q)) }));

  async function check() {
    if (!choice || busy) return;
    setBusy(true);
    setError(null);
    try {
      const res = await source.answer(question.id, choice, Math.max(0, Math.min(Date.now() - shownAt.current, 3_600_000)));
      patchQuestion(question.id, { result: res.result });
      setSet((s) => ({ ...s, answeredCount: res.answeredCount, correctCount: res.correctCount }));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  }

  async function finish() {
    setBusy(true);
    setError(null);
    try {
      setSet(await source.finish());
      window.scrollTo({ top: 0 });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  }

  async function toggleBookmark() {
    const saved = !question.bookmarked;
    patchQuestion(question.id, { bookmarked: saved });
    const params = { params: { path: { questionId: question.id } } };
    const res = saved ? await api.PUT("/v1/bookmarks/{questionId}", params) : await api.DELETE("/v1/bookmarks/{questionId}", params);
    if (res.error) patchQuestion(question.id, { bookmarked: !saved });
  }

  useEffect(() => {
    shownAt.current = Date.now();
  }, []);

  if (finished && !reviewing) {
    return (
      <Summary
        set={set}
        signedIn={signedIn}
        onExit={offline?.onExit}
        onReview={() => {
          setReviewing(true);
          goTo(0);
        }}
      />
    );
  }

  const result = question.result;
  const exitHref = signedIn ? "/practice" : `/exams/${set.examCode}/${set.subjectSlug}`;

  const circle = "grid size-11 shrink-0 place-items-center rounded-full text-ink";

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex flex-wrap items-center gap-x-2 px-3 pt-1 lg:min-h-16 lg:gap-x-4 lg:bg-white lg:px-6 lg:py-2.5">
        {offline ? (
          <button type="button" onClick={offline.onExit} aria-label="Leave practice. Your answers are saved." className={`${circle} bg-white lg:bg-ground`}>
            <Icon name="close" size={22} />
          </button>
        ) : (
          <Link href={exitHref} aria-label="Leave practice. Your answers are saved." className={`${circle} bg-white lg:bg-ground`}>
            <Icon name="close" size={22} />
          </Link>
        )}
        <p className="min-w-0 flex-1 truncate pl-1 text-15 font-semibold lg:flex-none">
          {set.subjectName}
          <span className="hidden lg:inline"> · {question.topicName}</span>
        </p>
        <div
          className="order-last mx-2 mt-2 h-1.5 basis-full rounded-full bg-line lg:order-none lg:mx-0 lg:mt-0 lg:max-w-90 lg:flex-1 lg:basis-40"
          role="progressbar"
          aria-label="Questions answered"
          aria-valuemin={0}
          aria-valuemax={set.questionCount}
          aria-valuenow={set.answeredCount}
        >
          <div className="h-full rounded-full bg-violet" style={{ width: `${(set.answeredCount / set.questionCount) * 100}%` }} />
        </div>
        <h1 ref={headingRef} tabIndex={-1} className="shrink-0 px-1 text-13 font-normal text-muted outline-none lg:ml-auto lg:text-sm">
          <span className="sr-only lg:not-sr-only">Question </span>
          {question.position} of {set.questionCount}
        </h1>
        {connected ? (
          <button
            type="button"
            onClick={() => void toggleBookmark()}
            aria-pressed={question.bookmarked}
            aria-label={question.bookmarked ? "Remove from saved questions" : "Save this question"}
            className={`${circle} ${question.bookmarked ? "bg-orange" : "bg-white lg:bg-ground"}`}
          >
            <Icon name="bookmark" filled={question.bookmarked} />
          </button>
        ) : null}
      </header>

      <main id="main" className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-3.5 px-5 pt-5 lg:grid lg:max-w-[70rem] lg:flex-none lg:grid-cols-[3fr_2fr] lg:items-start lg:gap-6 lg:px-6 lg:py-8">
        <div className="contents lg:flex lg:min-w-0 lg:flex-col lg:gap-3.5">
          <div className="flex flex-wrap items-center gap-2">
            {question.isSample ? <span className="badge">Sample question</span> : null}
            <span className="tag whitespace-normal lg:hidden">{question.topicName}</span>
            {question.year ? <span className="tag">{question.year}</span> : null}
          </div>

          {index === 0 && !finished ? <SetNote set={set} /> : null}

          {passage ? (
            <details open className="rounded-[1.25rem] bg-sky px-4 py-3.5" data-testid="passage">
              <summary className="min-h-6 cursor-pointer text-xs font-bold">{passage.title || "Read the passage"}</summary>
              <RichText source={passage.body} lang={passage.lang} dir={passage.dir} className="mt-1.5 text-sm leading-[1.55]" />
            </details>
          ) : null}

          <div className={`leading-[1.45] font-medium lg:mb-2 lg:text-2xl lg:leading-[1.4] ${passage ? "text-base" : "text-lg"}`} data-testid="stem">
            <RichText source={question.stem} lang={question.lang} dir={question.dir} />
          </div>

          {question.image ? (
            <div className="self-start rounded-[1.25rem] bg-white p-3">
              {/* The size is reserved up front so the page does not jump when the image arrives. */}
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={question.image.url.startsWith("data:") ? question.image.url : publicConfig.apiUrl + question.image.url}
                alt={question.image.alt}
                width={question.image.width}
                height={question.image.height}
                loading="lazy"
                decoding="async"
                className="h-auto max-w-full"
              />
            </div>
          ) : null}

          <fieldset className="min-w-0" disabled={busy}>
            <legend className="sr-only">Choose one answer</legend>
            <div className="space-y-2">
              {question.options.map((o) => {
                const picked = result ? result.selectedOptionId === o.id : choice === o.id;
                const isRight = result?.correctOptionId === o.id;
                const isWrongPick = result !== undefined && picked && !isRight;
                let tone = "border-border bg-white";
                let letter = "text-muted";
                if (isRight) {
                  tone = "border-correct bg-correct-tint ring-1 ring-correct";
                  letter = "text-correct";
                } else if (isWrongPick) {
                  tone = "border-wrong bg-wrong-tint ring-1 ring-wrong";
                  letter = "text-wrong";
                } else if (picked) {
                  tone = "border-violet bg-lavender-tint ring-1 ring-violet";
                  letter = "text-violet";
                }
                return (
                  <label key={o.id} className={`flex min-h-12.5 flex-wrap items-center gap-x-3 gap-y-0.5 rounded-row border px-4 py-1.5 text-15 leading-[1.35] ${tone} ${result ? "" : "cursor-pointer"}`}>
                    <input
                      type="radio"
                      name={`q-${question.id}`}
                      value={o.id}
                      checked={picked}
                      disabled={result !== undefined || finished}
                      onChange={() => setChoice(o.id)}
                      className="sr-only"
                    />
                    <span aria-hidden className={`w-4 shrink-0 font-bold ${letter}`}>
                      {o.label}
                    </span>
                    <span className="sr-only">Option {o.label}:</span>
                    <RichText source={o.body} lang={o.lang ?? question.lang} dir={o.dir ?? question.dir} className="min-w-0 flex-1" />
                    {isRight ? <span className="shrink-0 text-13 font-semibold text-correct">✓ Correct answer</span> : null}
                    {isWrongPick ? <span className="shrink-0 text-13 font-semibold text-wrong">✗ Your answer</span> : null}
                  </label>
                );
              })}
            </div>
          </fieldset>
        </div>

        <div className="contents lg:sticky lg:top-6 lg:flex lg:min-w-0 lg:flex-col lg:gap-3">
          <div aria-live="polite" className="flex flex-col gap-3 empty:hidden">
            {result ? (
              <section className="flex flex-col gap-1.5 rounded-row bg-white px-4 py-3.5" data-testid="feedback">
                <h2 className={`flex items-center gap-1.5 font-display text-15 font-bold ${result.isCorrect ? "text-correct" : "text-wrong"}`}>
                  <Icon name={result.isCorrect ? "check" : "close"} size={18} strokeWidth={2.5} />
                  {result.isCorrect ? "Correct" : "Not quite"}
                </h2>
                <RichText source={result.explanation} lang={question.lang === "ar" ? "en" : question.lang} className="text-sm leading-[1.55] text-ink-soft" />
                {connected ? <ReportProblem key={question.id} questionId={question.id} /> : null}
              </section>
            ) : null}
            {finished && !result ? <p className="card text-sm font-semibold">You did not answer this question.</p> : null}
            {error ? (
              <p role="alert" className="alert-error">
                {error}
              </p>
            ) : null}
          </div>

          <footer className="sticky bottom-0 -mx-5 mt-auto flex gap-2 bg-ground/95 px-5 pt-3 pb-[max(1.25rem,env(safe-area-inset-bottom))] backdrop-blur lg:static lg:mx-0 lg:mt-0 lg:bg-transparent lg:p-0 lg:backdrop-blur-none">
            <button type="button" className="btn-secondary px-4.5" disabled={index === 0 || busy} onClick={() => goTo(index - 1)} aria-label="Back: previous question">
              Back
            </button>
            {finished ? (
              isLast ? (
                <button type="button" className="btn-primary flex-1 px-3 whitespace-nowrap" onClick={() => setReviewing(false)}>
                  Back to result
                </button>
              ) : (
                <button type="button" className="btn-primary flex-1 px-3 whitespace-nowrap" onClick={() => goTo(index + 1)}>
                  Next question
                </button>
              )
            ) : !result ? (
              <button type="button" className="btn-primary flex-1 px-3 whitespace-nowrap" disabled={!choice || busy} onClick={() => void check()}>
                {busy ? "Checking…" : "Check answer"}
              </button>
            ) : isLast ? (
              <button type="button" className="btn-primary flex-1 px-3 whitespace-nowrap" disabled={busy} onClick={() => void finish()}>
                {busy ? "Finishing…" : "Finish and see result"}
              </button>
            ) : (
              <button type="button" className="btn-primary flex-1 px-3 whitespace-nowrap" onClick={() => goTo(index + 1)}>
                Next question
              </button>
            )}
            {!finished && !result && !isLast ? (
              <button type="button" className="btn-secondary px-4.5" disabled={busy} onClick={() => goTo(index + 1)}>
                Skip
              </button>
            ) : null}
            {!finished && !result && isLast ? (
              <button type="button" className="btn-secondary px-4.5" disabled={busy} onClick={() => void finish()}>
                Finish
              </button>
            ) : null}
          </footer>
        </div>
      </main>
    </div>
  );
}

/** What the day's limit did to this set: fewer questions than asked for, or points spent. */
function SetNote({ set }: { set: PracticeSet }) {
  if (set.shortenedByLimit) {
    return (
      <p className="alert-info" data-testid="set-shortened">
        This set is shorter than you asked for: {set.questionCount === 1 ? "1 free question was" : `${set.questionCount} free questions were`} left for the day. More come at midnight.
      </p>
    );
  }
  if (set.pointsCharged) {
    return (
      <p className="alert-info" data-testid="set-charged">
        This set cost {set.pointsCharged === 1 ? "1 point" : `${set.pointsCharged} points`}.
      </p>
    );
  }
  return null;
}

function Summary({ set, signedIn, onReview, onExit }: { set: PracticeSet; signedIn: boolean; onReview: () => void; onExit?: () => void }) {
  const percent = set.questionCount ? Math.round((set.correctCount / set.questionCount) * 100) : 0;
  const skipped = set.questionCount - set.answeredCount;
  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-2xl flex-col gap-4 px-5 pt-6 pb-5 lg:min-h-0 lg:py-10">
      <h1 className="title-page">Practice complete</h1>
      <section className="flex flex-col gap-2 rounded-hero bg-mint p-4.5" aria-label="Your score">
        <p className="font-display text-5xl leading-none font-bold" data-testid="score">
          {set.correctCount} <span className="font-sans text-lg font-semibold text-ink-soft">/ {set.questionCount}</span>
        </p>
        <p className="text-13 text-ink-soft">
          {set.subjectName} · {percent}% correct{skipped > 0 ? ` · ${skipped} not answered` : ""}
        </p>
      </section>

      <SetNote set={set} />

      <section aria-labelledby="by-topic">
        <h2 id="by-topic" className="title-section">
          By topic
        </h2>
        <ul className="mt-2.5 rounded-row bg-white px-4 text-sm">
          {[...set.topics]
            .sort((a, b) => a.correct / a.total - b.correct / b.total)
            .map((t) => (
              <li key={t.topicId} className="flex min-h-11.5 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
                <span className="text-muted">{t.name}</span>
                <span className="shrink-0 font-bold">
                  {t.correct} of {t.total}
                </span>
              </li>
            ))}
        </ul>
      </section>

      {!signedIn ? (
        <section className="flex flex-col gap-2 rounded-hero bg-orange p-4.5">
          <h2 className="font-display text-22 leading-tight font-bold">Keep this result</h2>
          <p className="text-sm text-ink-soft">Create a free account now and this practice set, and the questions you missed, are saved to it.</p>
          <Link href="/sign-up" className="btn-primary mt-1.5">
            Create a free account
          </Link>
        </section>
      ) : null}

      <div className="mt-auto flex flex-col gap-2 pt-2">
        {onExit ? (
          <button type="button" className="btn-primary" onClick={onExit}>
            Back to offline practice
          </button>
        ) : signedIn ? (
          <Link href={`/practice?subject=${set.subjectSlug}`} className="btn-primary">
            Practise again
          </Link>
        ) : null}
        <button type="button" className="btn-secondary" onClick={onReview}>
          Review the questions
        </button>
        {signedIn && !onExit ? (
          <Link href="/home" className="btn-ghost">
            Home
          </Link>
        ) : null}
      </div>
    </main>
  );
}
