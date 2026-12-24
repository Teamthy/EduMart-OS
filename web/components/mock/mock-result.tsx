"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { Icon } from "@/components/icons";
import { ReportProblem } from "@/components/report-problem";
import { RichText } from "@/components/rich-text";
import type { MockExam, MockQuestion } from "@/lib/api/client";
import { formatScore } from "@/lib/format";
import { formatLength, formatTimeUsed } from "@/lib/mock/timer";
import { QuestionContent } from "./question-content";

type Filter = "all" | "wrong" | "unanswered";
const PAGE = 20;

function outcome(q: MockQuestion): "correct" | "wrong" | "unanswered" {
  if (!q.selectedOptionId) return "unanswered";
  return q.key?.isCorrect ? "correct" : "wrong";
}

/** The scored exam: the mark, where it came from, and every question with its answer explained. */
export function MockResult({ exam }: { exam: MockExam }) {
  const [filter, setFilter] = useState<Filter>("all");
  const [shown, setShown] = useState(PAGE);

  const counts = useMemo(() => {
    const c = { all: exam.questions.length, wrong: 0, unanswered: 0 };
    for (const q of exam.questions) {
      const o = outcome(q);
      if (o === "wrong") c.wrong++;
      if (o === "unanswered") c.unanswered++;
    }
    return c;
  }, [exam.questions]);
  const listed = useMemo(() => (filter === "all" ? exam.questions : exam.questions.filter((q) => outcome(q) === filter)), [exam.questions, filter]);
  const fullCount = exam.subjects.reduce((sum, s) => sum + s.fullQuestionCount, 0);
  const topics = useMemo(() => [...exam.topics].sort((a, b) => a.correct / a.total - b.correct / b.total || b.total - a.total), [exam.topics]);
  const subjectOf = (slug: string) => exam.subjects.find((s) => s.slug === slug);

  const filters: { value: Filter; label: string }[] = [
    { value: "all", label: "All" },
    { value: "wrong", label: "Wrong" },
    { value: "unanswered", label: "Unanswered" },
  ];

  return (
    <main id="main" className="mx-auto flex w-full max-w-2xl flex-col gap-5 px-5 pt-6 pb-10 lg:max-w-3xl lg:py-10">
      <h1 className="title-page">Mock exam result</h1>

      <section className="flex flex-col gap-2 rounded-hero bg-orange p-4.5" aria-label="Your score">
        <p className="font-display text-5xl leading-none font-bold" data-testid="score">
          {formatScore(exam.score ?? 0)} <span className="font-sans text-lg font-semibold text-ink-soft">/ {formatScore(exam.maxScore)}</span>
        </p>
        <p className="text-13 text-ink-soft">
          {exam.subjects.map((s) => s.name).join(", ")} · {exam.correctCount ?? 0} of {exam.questionCount} correct
          {counts.unanswered > 0 ? ` · ${counts.unanswered} not answered` : ""}
        </p>
        {exam.timeUsedSeconds !== undefined ? (
          <p className="text-13 text-ink-soft">
            Time used: {formatTimeUsed(exam.timeUsedSeconds)} of {formatLength(exam.durationSeconds)}
          </p>
        ) : null}
      </section>

      {exam.status === "auto_submitted" ? (
        <p className="flex items-start gap-2 rounded-field bg-notice-tint p-3 text-sm font-semibold text-notice" data-testid="auto-submitted">
          <Icon name="clock" size={18} className="mt-0.5" />
          Time ran out — your exam was submitted automatically.
        </p>
      ) : null}
      {exam.shortened ? (
        <p className="alert-info" data-testid="shortened">
          Shortened mock: the question bank is still small, so this had {exam.questionCount} questions instead of {fullCount} and the time was scaled to match.
        </p>
      ) : null}

      {exam.subjects.length > 1 ? (
        <section aria-labelledby="by-subject">
          <h2 id="by-subject" className="title-section">
            By subject
          </h2>
          <ul className="mt-2.5 rounded-row bg-white px-4 text-sm">
            {exam.subjects.map((s) => (
              <li key={s.slug} className="flex min-h-13 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
                <span className="min-w-0">
                  <span className="block font-semibold">{s.name}</span>
                  <span className="block text-xs text-muted">
                    {s.correctCount ?? 0} of {s.questionCount} correct
                  </span>
                </span>
                <span className="shrink-0 font-display text-17 font-bold">
                  {formatScore(s.score ?? 0)} <span className="font-sans text-xs font-semibold text-muted">/ {formatScore(s.maxScore)}</span>
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {topics.length > 0 ? (
        <section aria-labelledby="by-topic">
          <h2 id="by-topic" className="title-section">
            By topic, weakest first
          </h2>
          <ul className="mt-2.5 rounded-row bg-white px-4 text-sm" data-testid="topics">
            {topics.map((t) => (
              <li key={t.topicId} className="flex min-h-11.5 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
                <span className="text-muted">{t.name}</span>
                <span className="shrink-0 font-bold">
                  {t.correct} of {t.total}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <div className="flex flex-col gap-2 sm:flex-row">
        <Link href="/practice" className="btn-primary sm:flex-1">
          Practise your missed questions
        </Link>
        <Link href="/mocks" className="btn-secondary sm:flex-1">
          Back to mock exams
        </Link>
      </div>

      <section aria-labelledby="review-heading" className="flex flex-col gap-3">
        <h2 id="review-heading" className="title-section">
          Review your answers
        </h2>
        <div role="group" aria-label="Show" className="flex flex-wrap gap-2">
          {filters.map((f) => (
            <button
              key={f.value}
              type="button"
              aria-pressed={filter === f.value}
              onClick={() => {
                setFilter(f.value);
                setShown(PAGE);
              }}
              className={`min-h-11 rounded-full border px-4 text-sm font-semibold ${filter === f.value ? "border-ink bg-ink text-white" : "border-border bg-white text-ink"}`}
            >
              {f.label} ({counts[f.value]})
            </button>
          ))}
        </div>

        {listed.length === 0 ? <p className="card text-sm text-muted">{filter === "wrong" ? "No wrong answers." : "You answered every question."}</p> : null}
        <ol className="flex flex-col gap-6" data-testid="review">
          {listed.slice(0, shown).map((q) => (
            <ReviewItem key={q.id} question={q} exam={exam} subjectName={subjectOf(q.subjectSlug)?.name ?? ""} number={q.position - (subjectOf(q.subjectSlug)?.firstPosition ?? 1) + 1} />
          ))}
        </ol>
        {listed.length > shown ? (
          <button type="button" className="btn-secondary" onClick={() => setShown((n) => n + PAGE)}>
            Show more questions
          </button>
        ) : null}
      </section>
    </main>
  );
}

function ReviewItem({ question, exam, subjectName, number }: { question: MockQuestion; exam: MockExam; subjectName: string; number: number }) {
  const key = question.key;
  const result = outcome(question);
  const passage = exam.passages.find((p) => p.id === question.passageId);
  const heading = { correct: "Correct", wrong: "Not quite", unanswered: "Not answered" }[result];
  return (
    <li className="flex flex-col gap-3 border-t border-line pt-5 first:border-t-0 first:pt-1" data-outcome={result}>
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-display text-15 font-bold">
          Question {number}
          {exam.subjects.length > 1 ? ` · ${subjectName}` : ""}
        </h3>
        <span className="tag whitespace-normal">{question.topicName}</span>
        {question.isSample ? <span className="badge">Sample question</span> : null}
      </div>
      <QuestionContent question={question} passage={passage} passageOpen={false} />
      <ul className="space-y-2">
        {question.options.map((o) => {
          const picked = question.selectedOptionId === o.id;
          const isRight = key?.correctOptionId === o.id;
          const isWrongPick = picked && !isRight;
          let tone = "border-border bg-white";
          let letter = "text-muted";
          if (isRight) {
            tone = "border-correct bg-correct-tint ring-1 ring-correct";
            letter = "text-correct";
          } else if (isWrongPick) {
            tone = "border-wrong bg-wrong-tint ring-1 ring-wrong";
            letter = "text-wrong";
          }
          return (
            <li key={o.id} className={`flex min-h-12.5 flex-wrap items-center gap-x-3 gap-y-0.5 rounded-row border px-4 py-1.5 text-15 leading-[1.35] ${tone}`}>
              <span aria-hidden className={`w-4 shrink-0 font-bold ${letter}`}>
                {o.label}
              </span>
              <span className="sr-only">Option {o.label}:</span>
              <RichText source={o.body} lang={o.lang ?? question.lang} dir={o.dir ?? question.dir} className="min-w-0 flex-1" />
              {isRight ? <span className="basis-full ps-7 text-13 font-semibold text-correct">✓ Correct answer{picked ? " · Your answer" : ""}</span> : null}
              {isWrongPick ? <span className="basis-full ps-7 text-13 font-semibold text-wrong">✗ Your answer</span> : null}
            </li>
          );
        })}
      </ul>
      {key ? (
        <section className="flex flex-col gap-1.5 rounded-row bg-white px-4 py-3.5" data-testid="feedback">
          <h4 className={`flex items-center gap-1.5 font-display text-15 font-bold ${result === "correct" ? "text-correct" : result === "wrong" ? "text-wrong" : "text-notice"}`}>
            <Icon name={result === "correct" ? "check" : result === "wrong" ? "close" : "warning"} size={18} strokeWidth={2.5} />
            {heading}
          </h4>
          <RichText source={key.explanation} lang={question.lang === "ar" ? "en" : question.lang} className="text-sm leading-[1.55] text-ink-soft" />
          <ReportProblem questionId={question.id} />
        </section>
      ) : null}
    </li>
  );
}
