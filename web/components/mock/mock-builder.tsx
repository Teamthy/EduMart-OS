"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { ApiError, unwrap, type ExamFormat, type ExamSubject, type MockMode, type MockPlan } from "@/lib/api/client";
import { formatPoints, formatScore } from "@/lib/format";
import { inCatalogueOrder, initialSitting, SITTING_SIZE, toggleSitting } from "@/lib/mock/sitting";
import { formatLength } from "@/lib/mock/timer";
import { api } from "@/lib/session";
import { useExamSubjects } from "@/lib/use-catalogue";
import { shortfall } from "@/lib/wallet/cost";
import { usePointsGate } from "@/lib/wallet/use-points-gate";

type Review = { plan: MockPlan; slugs: string[]; clientRequestId: string };

function message(err: unknown): string {
  // A refused choice comes back as a 422 with the reason against the field; that is what to show.
  const field = err instanceof ApiError ? Object.values(err.fields)[0] : undefined;
  return field ?? (err instanceof Error ? err.message : "Something went wrong.");
}

/**
 * Choose the subjects, look at what the exam will contain, then start it. What a sitting is,
 * and whether this exam has one, comes from the catalogue; the API checks the choice.
 */
export function MockBuilder({ examCode, savedSubjectIds, staff, onConflict }: { examCode: string; savedSubjectIds: readonly string[]; staff: boolean; onConflict: () => void }) {
  const router = useRouter();
  const { start: startThroughGate, dialog } = usePointsGate();
  const subjects = useExamSubjects(examCode);
  const list = subjects.status === "ready" ? subjects.data : undefined;

  // An exam sat as one sitting says so on every subject's format, so one subject's is enough.
  const [format, setFormat] = useState<ExamFormat | null>();
  const probe = list?.[0]?.slug;
  useEffect(() => {
    if (!probe) return;
    let cancelled = false;
    void unwrap(api.GET("/v1/exams/{examCode}/subjects/{subjectSlug}", { params: { path: { examCode, subjectSlug: probe } } })).then(
      (detail) => !cancelled && setFormat(detail.format ?? null),
      () => !cancelled && setFormat(null),
    );
    return () => {
      cancelled = true;
    };
  }, [examCode, probe]);
  const hasSitting = format?.durationScope === "sitting";

  const [mode, setMode] = useState<MockMode>("sitting");
  const [chosen, setChosen] = useState<string[]>();
  const [subject, setSubject] = useState("");
  const [review, setReview] = useState<Review | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!list) return;
    setChosen((current) => current ?? initialSitting(list, savedSubjectIds));
    setSubject((current) => current || (list.find((s) => savedSubjectIds.includes(s.id)) ?? list[0])?.slug || "");
  }, [list, savedSubjectIds]);

  if (subjects.status === "error") {
    return (
      <p role="alert" className="alert-error mt-4">
        {subjects.message}
      </p>
    );
  }
  if (!list || format === undefined || !chosen) {
    return (
      <p className="mt-5 flex items-center gap-3 text-muted" role="status">
        <span aria-hidden className="spinner" />
        Loading subjects…
      </p>
    );
  }

  const sitting = hasSitting && mode === "sitting";
  const slugs = sitting ? inCatalogueOrder(chosen, list) : subject ? [subject] : [];
  const ready = sitting ? chosen.length === SITTING_SIZE : slugs.length === 1;

  async function plan(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const result = await unwrap(api.POST("/v1/mock-exams/plan", { body: { examCode, subjectSlugs: slugs } }));
      // One id for this review: a double tap or a retried request cannot start two exams.
      setReview({ plan: result, slugs, clientRequestId: crypto.randomUUID() });
      window.scrollTo({ top: 0 });
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  }

  async function start() {
    if (!review || busy) return;
    setBusy(true);
    setError(null);
    try {
      const { slugs: subjectSlugs, clientRequestId } = review;
      const exam = await startThroughGate({
        what: "mock",
        send: (usePoints) => unwrap(api.POST("/v1/mock-exams", { body: { examCode, subjectSlugs, clientRequestId, ...(usePoints ? { usePoints } : {}) } })),
      });
      if (exam) router.push(`/mock/${exam.id}`);
      else setBusy(false);
    } catch (err) {
      setError(message(err));
      setBusy(false);
      // Another exam is already running: show it instead of this form.
      if (err instanceof ApiError && err.status === 409) onConflict();
    }
  }

  if (review) {
    return (
      <>
        <PlanReview review={review} staff={staff} busy={busy} error={error} onStart={() => void start()} onBack={() => setReview(null)} />
        {dialog}
      </>
    );
  }

  return (
    <form onSubmit={plan} className="mt-5 flex flex-col gap-4 lg:max-w-xl">
      <h2 className="title-section">Start a mock exam</h2>

      {hasSitting ? (
        <fieldset className="min-w-0">
          <legend className="label">What kind?</legend>
          <div className="space-y-2">
            <label className="choice">
              <input type="radio" name="mode" className="size-5 shrink-0" checked={mode === "sitting"} onChange={() => setMode("sitting")} />
              <span className="flex-1">
                <span className="block text-15 font-semibold">Full sitting</span>
                <span className="block text-xs text-muted">{SITTING_SIZE} subjects on one clock, like exam day</span>
              </span>
            </label>
            <label className="choice">
              <input type="radio" name="mode" className="size-5 shrink-0" checked={mode === "subject"} onChange={() => setMode("subject")} />
              <span className="flex-1">
                <span className="block text-15 font-semibold">One subject</span>
                <span className="block text-xs text-muted">One paper with its share of the time</span>
              </span>
            </label>
          </div>
        </fieldset>
      ) : null}

      {sitting ? (
        <fieldset className="min-w-0">
          <legend className="label">Subjects</legend>
          <p className="mb-2 text-xs text-muted" aria-live="polite" data-testid="sitting-count">
            {chosen.length} of {SITTING_SIZE} chosen{chosen.length < SITTING_SIZE ? `. Choose ${SITTING_SIZE - chosen.length} more.` : "."}
          </p>
          <div className="grid gap-2 sm:grid-cols-2">
            {list.map((s) => (
              <SubjectBox key={s.id} subject={s} checked={chosen.includes(s.slug)} full={chosen.length >= SITTING_SIZE} onToggle={() => setChosen(toggleSitting(chosen, s))} />
            ))}
          </div>
        </fieldset>
      ) : (
        <div>
          <label htmlFor="mock-subject" className="label">
            Subject
          </label>
          <select id="mock-subject" className="field min-h-12 px-3" value={subject} onChange={(e) => setSubject(e.target.value)}>
            {list.map((s) => (
              <option key={s.id} value={s.slug}>
                {s.name}
              </option>
            ))}
          </select>
        </div>
      )}

      {error ? (
        <p role="alert" className="alert-error">
          {error}
        </p>
      ) : null}
      <button type="submit" className="btn-primary mt-1 w-full" disabled={busy || !ready}>
        {busy ? "Checking…" : "Review"}
      </button>
    </form>
  );
}

function SubjectBox({ subject, checked, full, onToggle }: { subject: ExamSubject; checked: boolean; full: boolean; onToggle: () => void }) {
  const locked = subject.isCompulsory || (full && !checked);
  return (
    <label className={`choice ${locked ? "cursor-not-allowed" : ""} ${locked && !checked ? "bg-ground" : ""}`}>
      <input type="checkbox" className="size-5.5 shrink-0" checked={checked} disabled={locked} onChange={onToggle} />
      <span className="flex-1 text-15 font-semibold">{subject.name}</span>
      {subject.isCompulsory ? <span className="text-xs font-bold text-muted">Compulsory</span> : null}
    </label>
  );
}

/** What starting will cost, from the plan itself. An API from before points sends no cost. */
function PlanCost({ plan }: { plan: MockPlan }) {
  const { costPoints: cost, balancePoints: balance = 0, freeMocksLeft = 0 } = plan;
  if (cost === undefined || (cost === 0 && freeMocksLeft === 0)) return null;
  if (cost === 0) {
    return (
      <p className="alert-info" data-testid="plan-cost">
        {freeMocksLeft === 1 ? "This is your free mock exam. The next one costs points." : `Free. You have ${freeMocksLeft} free mock exams left.`}
      </p>
    );
  }
  const missing = shortfall({ cost, balance });
  return (
    <div className="rounded-row bg-white px-4 text-sm" data-testid="plan-cost">
      <dl>
        <div className="flex min-h-12 items-center justify-between gap-3 border-b border-line">
          <dt className="text-muted">Cost</dt>
          <dd className="font-bold">{formatPoints(cost)}</dd>
        </div>
        <div className="flex min-h-12 items-center justify-between gap-3">
          <dt className="text-muted">You have</dt>
          <dd className="font-bold">{formatPoints(balance)}</dd>
        </div>
      </dl>
      {missing > 0 ? (
        <p className="flex flex-wrap items-center justify-between gap-x-3 border-t border-line py-1">
          <span>You need {formatPoints(missing)} more.</span>
          <Link href="/wallet" className="inline-flex min-h-12 items-center font-semibold text-violet underline">
            Top up
          </Link>
        </p>
      ) : null}
    </div>
  );
}

function PlanReview({ review, staff, busy, error, onStart, onBack }: { review: Review; staff: boolean; busy: boolean; error: string | null; onStart: () => void; onBack: () => void }) {
  const { plan } = review;
  const facts: [string, string][] = [
    ["Questions", String(plan.questionCount)],
    ["Time", formatLength(plan.durationSeconds)],
    ["Marks", formatScore(plan.maxScore)],
  ];
  return (
    <section className="mt-5 flex flex-col gap-4 lg:max-w-xl" aria-labelledby="review-title" data-testid="plan">
      <h2 id="review-title" className="title-section">
        {plan.mode === "sitting" ? "Full sitting" : "One subject"}: check before you start
      </h2>

      <dl className="grid grid-cols-3 gap-2">
        {facts.map(([label, value]) => (
          <div key={label} className="flex flex-col gap-1 rounded-row bg-white px-3 py-3">
            <dt className="text-xs text-muted">{label}</dt>
            <dd className="font-display text-17 leading-tight font-bold">{value}</dd>
          </div>
        ))}
      </dl>

      <ul className="rounded-row bg-white px-4 text-sm">
        {plan.subjects.map((s) => (
          <li key={s.slug} className="flex min-h-12 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
            <span className="font-semibold">{s.name}</span>
            <span className="shrink-0 text-muted">
              {s.questionCount} {s.questionCount === 1 ? "question" : "questions"} · {formatScore(s.maxScore)} marks
            </span>
          </li>
        ))}
      </ul>

      {plan.shortened ? (
        <p className="alert-info" data-testid="shortened">
          Shortened mock: the question bank is still small, so this has {plan.questionCount} questions instead of {plan.fullQuestionCount} and the time is scaled to match.
        </p>
      ) : null}

      {staff ? null : <PlanCost plan={plan} />}

      <div>
        <h3 className="label">The rules</h3>
        <ul className="list-disc space-y-1 ps-5 text-sm text-ink-soft">
          <li>The timer cannot be paused. It keeps running if you close the app.</li>
          <li>Your answers save as you go.</li>
          <li>The exam submits itself when time runs out.</li>
          <li>Answers and explanations are shown only after you submit.</li>
        </ul>
      </div>

      {error ? (
        <p role="alert" className="alert-error">
          {error}
        </p>
      ) : null}
      <div className="flex flex-col gap-2">
        <button type="button" className="btn-primary" disabled={busy} onClick={onStart}>
          {busy ? "Setting your paper…" : "Start mock exam"}
        </button>
        <button type="button" className="btn-secondary" disabled={busy} onClick={onBack}>
          Change subjects
        </button>
      </div>
    </section>
  );
}
