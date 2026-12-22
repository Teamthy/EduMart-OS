"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { RichText } from "@/components/rich-text";
import { ApiError, unwrap, type PracticeQuestion, type PracticeSet } from "@/lib/api/client";
import { publicConfig } from "@/lib/config";
import { api } from "@/lib/session";

type Props = { initial: PracticeSet; signedIn: boolean };

function firstUnanswered(set: PracticeSet): number {
  const i = set.questions.findIndex((q) => !q.result);
  return i === -1 ? set.questions.length - 1 : i;
}

export function PracticePlayer({ initial, signedIn }: Props) {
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
      const res = await unwrap(
        api.POST("/v1/practice-sets/{setId}/answers", {
          params: { path: { setId: set.id } },
          body: { questionId: question.id, optionId: choice, timeSpentMs: Math.min(Date.now() - shownAt.current, 3_600_000) },
        }),
      );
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
      setSet(await unwrap(api.POST("/v1/practice-sets/{setId}/finish", { params: { path: { setId: set.id } } })));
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
        onReview={() => {
          setReviewing(true);
          goTo(0);
        }}
      />
    );
  }

  const result = question.result;
  const exitHref = signedIn ? "/practice" : `/exams/${set.examCode}/${set.subjectSlug}`;

  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-2xl flex-col px-4 pb-6 pt-3">
      <header className="flex items-center gap-3">
        <Link href={exitHref} aria-label="Leave practice. Your answers are saved." className="grid size-12 shrink-0 place-items-center rounded-full border border-line bg-white">
          <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden>
            <path d="M6 6l12 12M18 6 6 18" />
          </svg>
        </Link>
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-semibold">{set.subjectName}</p>
          <div
            className="mt-1 h-2 overflow-hidden rounded-full bg-line"
            role="progressbar"
            aria-label="Questions answered"
            aria-valuemin={0}
            aria-valuemax={set.questionCount}
            aria-valuenow={set.answeredCount}
          >
            <div className="h-full rounded-full bg-ink" style={{ width: `${(set.answeredCount / set.questionCount) * 100}%` }} />
          </div>
        </div>
        {signedIn ? (
          <button
            type="button"
            onClick={() => void toggleBookmark()}
            aria-pressed={question.bookmarked}
            aria-label={question.bookmarked ? "Remove from saved questions" : "Save this question"}
            className={`grid size-12 shrink-0 place-items-center rounded-full border border-line ${question.bookmarked ? "bg-amber" : "bg-white"}`}
          >
            <svg viewBox="0 0 24 24" className="size-5" fill={question.bookmarked ? "currentColor" : "none"} stroke="currentColor" strokeWidth="2" strokeLinejoin="round" aria-hidden>
              <path d="M6 4h12v17l-6-4-6 4z" />
            </svg>
          </button>
        ) : null}
      </header>

      <main id="main" className="mt-4 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <h1 ref={headingRef} tabIndex={-1} className="text-base font-bold outline-none">
            Question {question.position} of {set.questionCount}
          </h1>
          <span className="rounded-full bg-brand-100 px-2.5 py-0.5 text-xs font-semibold text-brand-800">{question.topicName}</span>
          {question.isSample ? <span className="rounded-full bg-line px-2.5 py-0.5 text-xs font-semibold">Sample question</span> : null}
          {question.year ? <span className="rounded-full bg-line px-2.5 py-0.5 text-xs font-semibold">{question.year}</span> : null}
        </div>

        {passage ? (
          <details open className="card mt-3" data-testid="passage">
            <summary className="min-h-8 cursor-pointer font-semibold">{passage.title || "Read the passage"}</summary>
            <RichText source={passage.body} lang={passage.lang} dir={passage.dir} className="mt-2 text-[0.98rem] leading-relaxed" />
          </details>
        ) : null}

        <div className="mt-4 text-lg leading-relaxed" data-testid="stem">
          <RichText source={question.stem} lang={question.lang} dir={question.dir} />
        </div>

        {question.image ? (
          // The size is reserved up front so the page does not jump when the image arrives.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={publicConfig.apiUrl + question.image.url}
            alt={question.image.alt}
            width={question.image.width}
            height={question.image.height}
            loading="lazy"
            decoding="async"
            className="mt-3 h-auto max-w-full rounded-2xl border border-line bg-white"
          />
        ) : null}

        <fieldset className="mt-4" disabled={busy}>
          <legend className="sr-only">Choose one answer</legend>
          <div className="space-y-2.5">
            {question.options.map((o) => {
              const picked = result ? result.selectedOptionId === o.id : choice === o.id;
              const isRight = result?.correctOptionId === o.id;
              const isWrongPick = result !== undefined && picked && !isRight;
              let tone = "border-line bg-white";
              if (isRight) tone = "border-ink bg-mint";
              else if (isWrongPick) tone = "border-danger bg-red-50";
              else if (picked) tone = "border-ink bg-brand-100";
              return (
                <label key={o.id} className={`flex min-h-14 items-center gap-3 rounded-2xl border-2 px-3 py-2 ${tone} ${result ? "" : "cursor-pointer"}`}>
                  <input
                    type="radio"
                    name={`q-${question.id}`}
                    value={o.id}
                    checked={picked}
                    disabled={result !== undefined || finished}
                    onChange={() => setChoice(o.id)}
                    className="sr-only"
                  />
                  <span aria-hidden className={`grid size-9 shrink-0 place-items-center rounded-full text-sm font-bold ${picked || isRight ? "bg-ink text-white" : "bg-surface"}`}>
                    {o.label}
                  </span>
                  <span className="sr-only">Option {o.label}:</span>
                  <RichText source={o.body} lang={o.lang ?? question.lang} dir={o.dir ?? question.dir} className="min-w-0 flex-1" />
                  {isRight ? <span className="shrink-0 text-sm font-bold">✓ Correct answer</span> : null}
                  {isWrongPick ? <span className="shrink-0 text-sm font-bold text-danger">✗ Your answer</span> : null}
                </label>
              );
            })}
          </div>
        </fieldset>

        <div aria-live="polite">
          {result ? (
            <section className={`mt-4 rounded-3xl p-4 ${result.isCorrect ? "bg-mint" : "bg-amber"}`} data-testid="feedback">
              <h2 className="text-lg font-extrabold">{result.isCorrect ? "Correct" : "Not quite"}</h2>
              <RichText source={result.explanation} lang={question.lang === "ar" ? "en" : question.lang} className="mt-1 leading-relaxed" />
            </section>
          ) : null}
          {finished && !result ? <p className="card mt-4 text-sm font-semibold">You did not answer this question.</p> : null}
          {error ? (
            <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm font-semibold text-danger">
              {error}
            </p>
          ) : null}
        </div>
      </main>

      <footer className="sticky bottom-0 -mx-4 mt-5 flex gap-2 bg-surface/95 px-4 pb-[max(0.75rem,env(safe-area-inset-bottom))] pt-3 backdrop-blur">
        <button type="button" className="btn-secondary" disabled={index === 0 || busy} onClick={() => goTo(index - 1)} aria-label="Previous question">
          Back
        </button>
        {finished ? (
          isLast ? (
            <button type="button" className="btn-primary flex-1" onClick={() => setReviewing(false)}>
              Back to result
            </button>
          ) : (
            <button type="button" className="btn-primary flex-1" onClick={() => goTo(index + 1)}>
              Next question
            </button>
          )
        ) : !result ? (
          <button type="button" className="btn-primary flex-1" disabled={!choice || busy} onClick={() => void check()}>
            {busy ? "Checking…" : "Check answer"}
          </button>
        ) : isLast ? (
          <button type="button" className="btn-primary flex-1" disabled={busy} onClick={() => void finish()}>
            {busy ? "Finishing…" : "Finish and see result"}
          </button>
        ) : (
          <button type="button" className="btn-primary flex-1" onClick={() => goTo(index + 1)}>
            Next question
          </button>
        )}
        {!finished && !result && !isLast ? (
          <button type="button" className="btn-secondary" disabled={busy} onClick={() => goTo(index + 1)}>
            Skip
          </button>
        ) : null}
        {!finished && !result && isLast ? (
          <button type="button" className="btn-secondary" disabled={busy} onClick={() => void finish()}>
            Finish
          </button>
        ) : null}
      </footer>
    </div>
  );
}

function Summary({ set, signedIn, onReview }: { set: PracticeSet; signedIn: boolean; onReview: () => void }) {
  const percent = set.questionCount ? Math.round((set.correctCount / set.questionCount) * 100) : 0;
  const skipped = set.questionCount - set.answeredCount;
  return (
    <main id="main" className="mx-auto w-full max-w-2xl px-4 pb-10 pt-6">
      <h1 className="text-2xl font-extrabold">Practice complete</h1>
      <section className="mt-4 rounded-3xl bg-lilac p-5" aria-label="Your score">
        <p className="text-sm font-semibold">{set.subjectName}</p>
        <p className="mt-1 text-5xl font-extrabold leading-none" data-testid="score">
          {set.correctCount} / {set.questionCount}
        </p>
        <p className="mt-2 font-semibold">
          {percent}% correct{skipped > 0 ? ` · ${skipped} not answered` : ""}
        </p>
      </section>

      <section className="mt-6" aria-labelledby="by-topic">
        <h2 id="by-topic" className="text-lg font-bold">
          By topic
        </h2>
        <ul className="mt-2 space-y-2">
          {[...set.topics]
            .sort((a, b) => a.correct / a.total - b.correct / b.total)
            .map((t) => (
              <li key={t.topicId} className="card flex items-center justify-between gap-3">
                <span className="font-semibold">{t.name}</span>
                <span className="shrink-0 text-sm font-semibold">
                  {t.correct} of {t.total}
                </span>
              </li>
            ))}
        </ul>
      </section>

      {!signedIn ? (
        <section className="mt-6 rounded-3xl bg-amber p-5">
          <h2 className="text-lg font-extrabold">Keep this result</h2>
          <p className="mt-1 text-sm font-medium">Create a free account now and this practice set, and the questions you missed, are saved to it.</p>
          <Link href="/sign-up" className="btn-primary mt-3">
            Create a free account
          </Link>
        </section>
      ) : null}

      <div className="mt-6 flex flex-col gap-3">
        <button type="button" className="btn-secondary" onClick={onReview}>
          Review the questions
        </button>
        {signedIn ? (
          <>
            <Link href={`/practice?subject=${set.subjectSlug}`} className="btn-primary">
              Practise again
            </Link>
            <Link href="/home" className="btn-secondary">
              Home
            </Link>
          </>
        ) : null}
      </div>
    </main>
  );
}
