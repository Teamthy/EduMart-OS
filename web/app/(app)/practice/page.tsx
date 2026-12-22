"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, type FormEvent } from "react";
import { ApiError, unwrap, type ExamSubjectDetail, type PracticeSetSummary, type PracticeSource, type StudyBank } from "@/lib/api/client";
import { api, useSession } from "@/lib/session";
import { useExamSubjects } from "@/lib/use-catalogue";

const COUNTS = [5, 10, 20, 40];

export default function PracticePage() {
  return (
    <Suspense fallback={null}>
      <PracticeBuilder />
    </Suspense>
  );
}

function PracticeBuilder() {
  const session = useSession();
  const router = useRouter();
  const params = useSearchParams();
  const examCode = session.status === "ready" ? session.profile.targetExam : undefined;
  const subjects = useExamSubjects(examCode);

  const [subject, setSubject] = useState(params.get("subject") ?? "");
  const [detail, setDetail] = useState<ExamSubjectDetail | null>(null);
  const [bank, setBank] = useState<StudyBank | null>(null);
  const [topics, setTopics] = useState<string[]>([]);
  const [source, setSource] = useState<PracticeSource>("bank");
  const [count, setCount] = useState(10);
  const [open, setOpen] = useState<PracticeSetSummary[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void unwrap(api.GET("/v1/practice-sets", { params: { query: { status: "in_progress" } } })).then(
      (page) => setOpen(page.data),
      () => setOpen([]),
    );
  }, []);

  // Default to the first subject once the list arrives.
  useEffect(() => {
    if (subjects.status === "ready" && !subjects.data.some((s) => s.slug === subject)) {
      setSubject(subjects.data[0]?.slug ?? "");
    }
  }, [subjects, subject]);

  useEffect(() => {
    if (!examCode || !subject) return;
    let cancelled = false;
    setDetail(null);
    setBank(null);
    setTopics([]);
    setSource("bank");
    const path = { examCode, subjectSlug: subject };
    void unwrap(api.GET("/v1/exams/{examCode}/subjects/{subjectSlug}", { params: { path } })).then((d) => !cancelled && setDetail(d), () => undefined);
    void unwrap(api.GET("/v1/me/study-bank", { params: { query: path } })).then((b) => !cancelled && setBank(b), () => undefined);
    return () => {
      cancelled = true;
    };
  }, [examCode, subject]);

  if (session.status !== "ready" || !examCode) return null;

  async function start(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const set = await unwrap(
        api.POST("/v1/practice-sets", {
          body: {
            examCode: examCode!,
            subjectSlug: subject,
            count,
            source,
            topicIds: source === "bank" && topics.length > 0 ? topics : undefined,
            clientRequestId: crypto.randomUUID(),
          },
        }),
      );
      router.push(`/practice/${set.id}`);
    } catch (err) {
      const fieldMessage = err instanceof ApiError ? Object.values(err.fields)[0] : undefined;
      setError(fieldMessage ?? (err instanceof Error ? err.message : "Something went wrong."));
      setBusy(false);
    }
  }

  const sources: { value: PracticeSource; label: string; hint: string; available: boolean }[] = [
    { value: "bank", label: "All questions", hint: "New questions first", available: true },
    { value: "missed", label: "Questions I missed", hint: bank ? `${bank.missed} waiting` : "", available: (bank?.missed ?? 0) > 0 },
    { value: "bookmarks", label: "Saved questions", hint: bank ? `${bank.bookmarked} saved` : "", available: (bank?.bookmarked ?? 0) > 0 },
  ];

  return (
    <>
      <h1 className="text-2xl font-extrabold">Practice</h1>

      {open.length > 0 ? (
        <section className="mt-4" aria-labelledby="resume-heading">
          <h2 id="resume-heading" className="text-lg font-bold">
            Carry on
          </h2>
          <ul className="mt-2 space-y-2">
            {open.map((s) => (
              <li key={s.id}>
                <Link href={`/practice/${s.id}`} className="flex min-h-14 items-center justify-between gap-3 rounded-3xl bg-sky p-4">
                  <span className="font-bold">{s.subjectName}</span>
                  <span className="shrink-0 text-sm font-semibold">
                    {s.answeredCount} of {s.questionCount} answered
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <form onSubmit={start} className="mt-6 space-y-5">
        <h2 className="text-lg font-bold">Start a new set</h2>
        <div>
          <label htmlFor="subject" className="label">
            Subject
          </label>
          <select id="subject" className="field" value={subject} onChange={(e) => setSubject(e.target.value)} disabled={subjects.status !== "ready"}>
            {subjects.status === "ready" ? subjects.data.map((s) => <option key={s.id} value={s.slug}>{s.name}</option>) : <option>Loading…</option>}
          </select>
        </div>

        <fieldset>
          <legend className="label">Questions from</legend>
          <div className="space-y-2">
            {sources.map((s) => (
              <label key={s.value} className={`flex min-h-12 items-center gap-3 rounded-2xl border border-line bg-white px-3 ${s.available ? "" : "opacity-60"}`}>
                <input type="radio" name="source" className="size-5" value={s.value} checked={source === s.value} disabled={!s.available} onChange={() => setSource(s.value)} />
                <span className="flex-1 font-semibold">{s.label}</span>
                <span className="text-sm text-muted">{s.hint}</span>
              </label>
            ))}
          </div>
        </fieldset>

        {source === "bank" ? (
          <fieldset>
            <legend className="label">Topics</legend>
            <p className="mb-2 text-sm text-muted">Leave all unticked to practise every topic.</p>
            <div className="space-y-2">
              {detail ? (
                detail.topics.map((t) => (
                  <label key={t.id} className="flex min-h-12 items-center gap-3 rounded-2xl border border-line bg-white px-3">
                    <input
                      type="checkbox"
                      className="size-5"
                      checked={topics.includes(t.id)}
                      onChange={(e) => setTopics((cur) => (e.target.checked ? [...cur, t.id] : cur.filter((id) => id !== t.id)))}
                    />
                    <span className="flex-1 font-semibold">{t.name}</span>
                    <span className="text-sm text-muted">{t.publishedQuestions}</span>
                  </label>
                ))
              ) : (
                <p className="text-muted" role="status">
                  Loading topics…
                </p>
              )}
            </div>
          </fieldset>
        ) : null}

        <fieldset>
          <legend className="label">How many questions?</legend>
          <div className="grid grid-cols-4 gap-2">
            {COUNTS.map((n) => (
              <button key={n} type="button" aria-pressed={count === n} onClick={() => setCount(n)} className={count === n ? "btn-primary px-0" : "btn-secondary px-0"}>
                {n}
              </button>
            ))}
          </div>
        </fieldset>

        {error ? (
          <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm font-semibold text-danger">
            {error}
          </p>
        ) : null}
        <button type="submit" className="btn-primary w-full" disabled={busy || !subject}>
          {busy ? "Building your set…" : "Start practice"}
        </button>
      </form>
    </>
  );
}
