"use client";

import Link from "next/link";
import { Icon } from "@/components/icons";
import { NextStepCard } from "@/components/next-step-card";
import { StreakStrip } from "@/components/streak-strip";
import type { Progress, WeakTopic } from "@/lib/api/client";
import { formatScore } from "@/lib/format";
import { accuracyTone, percent, SUGGESTED_SET_SIZE } from "@/lib/progress";
import { useProgress } from "@/lib/use-progress";
import { useStartSet } from "@/lib/use-start-set";

const dateFormat = new Intl.DateTimeFormat("en-NG", { day: "numeric", month: "short", year: "numeric" });

export default function ProgressPage() {
  const progress = useProgress();
  return (
    <>
      <h1 className="title-page">Your progress</h1>
      {progress.status === "loading" ? (
        <p className="mt-5 flex items-center gap-3 text-muted" role="status">
          <span aria-hidden className="spinner" />
          Loading…
        </p>
      ) : null}
      {progress.status === "error" ? (
        <p role="alert" className="alert-error mt-4">
          {progress.message}
        </p>
      ) : null}
      {progress.status === "ready" ? <Dashboard data={progress.data} /> : null}
    </>
  );
}

function Dashboard({ data }: { data: Progress }) {
  const { totals, streak } = data;
  const accuracy = percent(totals.correctAnswers, totals.questionsAnswered);
  const attempts = totals.practiceSetsFinished + totals.mockExamsFinished;

  if (totals.questionsAnswered === 0) {
    return (
      <div className="mt-4 flex flex-col gap-3.5 lg:max-w-xl" data-testid="progress-empty">
        <p className="card text-sm text-muted">Nothing here yet. Your accuracy, weak topics and mock scores appear as soon as you answer your first question.</p>
        <NextStepCard progress={data} />
      </div>
    );
  }

  return (
    <div className="mt-4 flex flex-col gap-3.5 lg:grid lg:grid-cols-2 lg:items-start lg:gap-x-8 lg:gap-y-6">
      <div className="flex flex-col gap-3.5 lg:gap-6">
        <dl className="grid grid-cols-3 gap-2" data-testid="stats">
          <Stat colour="bg-lavender" value={accuracy === null ? "–" : `${accuracy}%`} label="Accuracy" />
          <Stat colour="bg-orange" value={String(attempts)} label={attempts === 1 ? "Attempt" : "Attempts"} />
          <Stat colour="bg-pink" value={streak.currentDays === 1 ? "1 day" : `${streak.currentDays} days`} label="Streak" />
        </dl>
        <p className="-mt-1.5 text-xs text-muted lg:-mt-4">
          {totals.correctAnswers} right of {totals.questionsAnswered} answered. Longest streak: {streak.longestDays === 1 ? "1 day" : `${streak.longestDays} days`}.
        </p>

        <StreakStrip streak={streak} activity={data.activity} />

        <section aria-labelledby="subjects-heading" data-testid="by-subject">
          <div className="flex items-baseline justify-between">
            <h2 id="subjects-heading" className="title-section">
              Accuracy by subject
            </h2>
            <p className="text-xs text-muted">Percent</p>
          </div>
          <ul className="mt-2.5 flex flex-col gap-2.5">
            {data.subjects.map((s) => {
              const score = percent(s.correct, s.attempted) ?? 0;
              return (
                <li key={`${s.examCode}/${s.subjectSlug}`} className="flex flex-col gap-1">
                  <div className="flex justify-between gap-3 text-sm">
                    <span>
                      {s.subjectName} <span className="text-xs text-muted">· {s.attempted} answered</span>
                    </span>
                    <b>{score}</b>
                  </div>
                  <div className="h-2 rounded bg-line" aria-hidden>
                    <div className="h-2 rounded bg-violet" style={{ width: `${score}%` }} />
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      </div>

      <div className="flex flex-col gap-3.5 lg:gap-6">
        <NextStepCard progress={data} />
        <WeakTopics topics={data.weakTopics} />

        <section aria-labelledby="mocks-heading" data-testid="mock-scores">
          <h2 id="mocks-heading" className="title-section">
            Mock exam scores
          </h2>
          {data.recentMocks.length === 0 ? (
            <p className="card mt-2.5 text-sm text-muted">
              You have not finished a mock exam yet.{" "}
              <Link href="/mocks" className="font-semibold text-violet">
                Take one
              </Link>{" "}
              to see how you would do on the day.
            </p>
          ) : (
            <ul className="mt-2.5 grid gap-2">
              {data.recentMocks.map((m) => (
                <li key={m.id}>
                  <Link href={`/mock/${m.id}`} className="row justify-between py-2.5">
                    <span className="min-w-0">
                      <span className="line-clamp-2 text-15 font-semibold">{m.subjectNames.join(", ")}</span>
                      <span className="block text-xs text-muted">
                        {dateFormat.format(new Date(m.finishedAt))} · {m.mode === "sitting" ? "Full sitting" : "One subject"}
                      </span>
                    </span>
                    <span className="flex shrink-0 items-center gap-1">
                      <span className="font-display text-17 font-bold">
                        {formatScore(m.score)} <span className="font-sans text-xs font-semibold text-muted">/ {formatScore(m.maxScore)}</span>
                      </span>
                      <Icon name="chevron" size={18} />
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}

function Stat({ colour, value, label }: { colour: string; value: string; label: string }) {
  return (
    <div className={`flex flex-col-reverse gap-1 rounded-[1.25rem] px-3 py-3.5 ${colour}`}>
      <dt className="text-xs text-ink-soft">{label}</dt>
      <dd className="font-display text-22 leading-none font-bold">{value}</dd>
    </div>
  );
}

function WeakTopics({ topics }: { topics: WeakTopic[] }) {
  const { start, busy, dialog } = useStartSet();
  return (
    <section aria-labelledby="weak-heading" data-testid="weak-topics">
      <div className="flex items-baseline justify-between">
        <h2 id="weak-heading" className="title-section">
          Weak topics
        </h2>
        <p className="text-xs text-muted">Lowest accuracy</p>
      </div>
      {topics.length === 0 ? (
        <p className="card mt-2.5 text-sm text-muted">No weak topics so far. A topic shows here after three answers if fewer than 60% were right.</p>
      ) : (
        <ul className="mt-2.5 flex flex-col gap-2">
          {topics.map((t) => {
            const score = percent(t.correct, t.attempted) ?? 0;
            return (
              <li key={t.topicId}>
                <button
                  type="button"
                  disabled={busy !== null}
                  onClick={() =>
                    void start(t.topicId, {
                      kind: "create",
                      body: { examCode: t.examCode, subjectSlug: t.subjectSlug, source: "bank", topicIds: [t.topicId], count: SUGGESTED_SET_SIZE },
                      fallback: `/practice?subject=${encodeURIComponent(t.subjectSlug)}`,
                    })
                  }
                  className="row w-full text-left active:bg-lavender-tint disabled:opacity-60"
                >
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="text-15 font-semibold">{t.topicName}</span>
                    <span className="text-xs text-muted">
                      {busy === t.topicId ? "Building your set…" : `${t.subjectName} · ${t.correct} right of ${t.attempted}`}
                    </span>
                  </span>
                  <span className={`text-sm font-bold whitespace-nowrap ${accuracyTone(score) === "wrong" ? "text-wrong" : "text-notice"}`}>{score}%</span>
                  <Icon name="chevron" size={18} className="text-muted" />
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {dialog}
    </section>
  );
}
