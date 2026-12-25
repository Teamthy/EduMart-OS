"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState, type FormEvent } from "react";
import { Icon } from "@/components/icons";
import { ApiError, unwrap, type ExamSubjectDetail, type PracticeSetSummary, type PracticeSource, type StudyBank } from "@/lib/api/client";
import { api, useSession } from "@/lib/session";
import { useExamSubjects } from "@/lib/use-catalogue";
import { askBeforeSet, reachable } from "@/lib/wallet/cost";
import { requestIds } from "@/lib/wallet/request-id";
import { useAllowance } from "@/lib/wallet/use-allowance";
import { usePointsGate } from "@/lib/wallet/use-points-gate";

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
  const [year, setYear] = useState<number | null>(null);
  const [open, setOpen] = useState<PracticeSetSummary[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { allowance, refresh } = useAllowance();
  const { start: startThroughGate, dialog } = usePointsGate();
  // The same choices pressed again are the same request, so a lost reply never builds a second set.
  const ids = useRef(requestIds());

  useEffect(() => {
    void unwrap(api.GET("/v1/practice-sets", { params: { query: { status: "in_progress" } } })).then(
      (page) => setOpen(page.data),
      () => setOpen([]),
    );
  }, []);

  // Default to the first subject once the list arrives.
  useEffect(() => {
    // Reads the latest choice, so a subject picked in the same instant is never overwritten.
    if (subjects.status !== "ready") return;
    const list = subjects.data;
    setSubject((current) => (list.some((s) => s.slug === current) ? current : (list[0]?.slug ?? "")));
  }, [subjects]);

  useEffect(() => {
    if (!examCode || !subject) return;
    let cancelled = false;
    setDetail(null);
    setBank(null);
    setTopics([]);
    setYear(null);
    setSource("bank");
    const path = { examCode, subjectSlug: subject };
    void unwrap(api.GET("/v1/exams/{examCode}/subjects/{subjectSlug}", { params: { path } })).then((d) => !cancelled && setDetail(d), () => undefined);
    void unwrap(api.GET("/v1/me/study-bank", { params: { query: path } })).then((b) => !cancelled && setBank(b), () => undefined);
    return () => {
      cancelled = true;
    };
  }, [examCode, subject]);

  if (session.status !== "ready" || !examCode) return null;

  /** How many questions the bank holds for the choices made, as far as the page knows. */
  function bankSizes(): (number | undefined)[] {
    if (source === "missed") return [bank?.missed];
    if (source === "bookmarks") return [bank?.bookmarked];
    if (!detail) return [];
    const inTopics = detail.topics.filter((t) => topics.length === 0 || topics.includes(t.id)).reduce((sum, t) => sum + t.publishedQuestions, 0);
    return [inTopics, years.find((y) => y.year === year)?.publishedQuestions];
  }

  async function start(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    const wanted = {
      examCode: examCode!,
      subjectSlug: subject,
      count,
      source,
      topicIds: source === "bank" && topics.length > 0 ? topics : undefined,
      year: source === "bank" && year !== null ? year : undefined,
    };
    const clientRequestId = ids.current.idFor(JSON.stringify(wanted));
    // A set never holds more than the bank does, so the price asked about counts only those.
    const size = reachable(count, ...bankSizes());
    try {
      const set = await startThroughGate({
        what: "practice",
        before: allowance ? askBeforeSet(allowance.wallet, allowance.pricing, size) : null,
        lookAgain: async () => {
          const now = await refresh();
          return askBeforeSet(now.wallet, now.pricing, size);
        },
        send: (agreed) => unwrap(api.POST("/v1/practice-sets", { body: { ...wanted, clientRequestId, ...agreed } })),
      });
      if (set) router.push(`/practice/${set.id}`);
      else setBusy(false);
    } catch (err) {
      const fieldMessage = err instanceof ApiError ? Object.values(err.fields)[0] : undefined;
      setError(fieldMessage ?? (err instanceof Error ? err.message : "Something went wrong."));
      setBusy(false);
    }
  }

  // An API from before years were listed sends none: the picker is simply not shown.
  const years = (detail as Partial<ExamSubjectDetail> | null)?.years ?? [];
  const sources: { value: PracticeSource; label: string; hint: string; available: boolean }[] = [
    { value: "bank", label: "All questions", hint: "New questions first", available: true },
    { value: "missed", label: "Questions I missed", hint: bank ? `${bank.missed} waiting` : "", available: (bank?.missed ?? 0) > 0 },
    { value: "bookmarks", label: "Saved questions", hint: bank ? `${bank.bookmarked} saved` : "", available: (bank?.bookmarked ?? 0) > 0 },
  ];

  return (
    <>
      <h1 className="title-page">Practice</h1>
      <p className="mt-1 text-sm text-muted">Instant feedback and a worked explanation after every answer.</p>

      <Link href="/offline" className="row mt-4 justify-between">
        <span className="flex items-center gap-3 text-15 font-semibold">
          <Icon name="download" size={20} />
          Offline practice
        </span>
        <Icon name="chevron" size={18} className="text-muted" />
      </Link>

      {open.length > 0 ? (
        <section className="mt-4" aria-labelledby="resume-heading">
          <h2 id="resume-heading" className="title-section">
            Carry on
          </h2>
          <ul className="mt-2.5 grid gap-2 lg:grid-cols-2">
            {open.map((s) => (
              <li key={s.id}>
                <Link href={`/practice/${s.id}`} className="flex min-h-14 items-center justify-between gap-3 rounded-[1.25rem] bg-sky px-4 py-2 text-ink">
                  <span className="text-15 font-semibold">{s.subjectName}</span>
                  <span className="flex shrink-0 items-center gap-1 text-13 font-semibold text-ink-soft">
                    {s.answeredCount} of {s.questionCount} answered
                    <Icon name="chevron" size={18} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <form onSubmit={start} className="mt-5 flex flex-col gap-4 lg:grid lg:grid-cols-2 lg:grid-rows-[auto_auto_auto_auto_auto_auto_1fr] lg:gap-x-8">
        <h2 className="title-section lg:col-start-1">Start a new set</h2>
        <div className="lg:col-start-1">
          <label htmlFor="subject" className="label">
            Subject
          </label>
          <select id="subject" className="field min-h-12 px-3" value={subject} onChange={(e) => setSubject(e.target.value)} disabled={subjects.status !== "ready"}>
            {subjects.status === "ready" ? subjects.data.map((s) => <option key={s.id} value={s.slug}>{s.name}</option>) : <option>Loading…</option>}
          </select>
        </div>

        <fieldset className="min-w-0 lg:col-start-1">
          <legend className="label">Questions from</legend>
          <div className="space-y-2">
            {sources.map((s) => (
              <label key={s.value} className={`choice ${s.available ? "" : "cursor-not-allowed bg-ground"}`}>
                <input type="radio" name="source" className="size-5 shrink-0" value={s.value} checked={source === s.value} disabled={!s.available} onChange={() => setSource(s.value)} />
                <span className="flex-1 text-15 font-semibold">{s.label}</span>
                <span className="text-xs text-muted">{s.hint}</span>
              </label>
            ))}
          </div>
        </fieldset>

        {source === "bank" ? (
          <fieldset className="min-w-0 lg:col-start-2 lg:row-span-7 lg:row-start-1">
            <legend className="label">Topics</legend>
            <p className="mb-2 text-xs text-muted">Leave all unticked to practise every topic.</p>
            <div className="space-y-2">
              {detail ? (
                detail.topics.map((t) => (
                  <label key={t.id} className="choice">
                    <input
                      type="checkbox"
                      className="size-5.5 shrink-0"
                      checked={topics.includes(t.id)}
                      onChange={(e) => setTopics((cur) => (e.target.checked ? [...cur, t.id] : cur.filter((id) => id !== t.id)))}
                    />
                    <span className="flex-1 text-15 font-semibold">{t.name}</span>
                    <span className="text-xs font-bold text-muted">{t.publishedQuestions}</span>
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

        {source === "bank" && years.length > 0 ? (
          <div className="lg:col-start-1">
            <label htmlFor="year" className="label">
              Past paper
            </label>
            <select id="year" className="field min-h-12 px-3" value={year ?? ""} onChange={(e) => setYear(e.target.value ? Number(e.target.value) : null)}>
              <option value="">Any year</option>
              {years.map((y) => (
                <option key={y.year} value={y.year}>
                  {y.year} · {y.publishedQuestions} {y.publishedQuestions === 1 ? "question" : "questions"}
                </option>
              ))}
            </select>
          </div>
        ) : null}

        <fieldset className="min-w-0 lg:col-start-1">
          <legend className="label">How many questions?</legend>
          <div className="grid grid-cols-4 gap-2">
            {COUNTS.map((n) => (
              <button
                key={n}
                type="button"
                aria-pressed={count === n}
                onClick={() => setCount(n)}
                className={`min-h-11 rounded-field border text-15 font-semibold ${count === n ? "border-ink bg-ink text-white" : "border-border bg-white text-ink"}`}
              >
                {n}
              </button>
            ))}
          </div>
        </fieldset>

        {error ? (
          <p role="alert" className="alert-error lg:col-start-1">
            {error}
          </p>
        ) : null}
        {allowance && !allowance.wallet.staff ? (
          <p className="text-xs text-muted lg:col-start-1" data-testid="free-left">
            {allowance.wallet.freeQuestionsLeftToday > 0
              ? `${allowance.wallet.freeQuestionsLeftToday} free ${allowance.wallet.freeQuestionsLeftToday === 1 ? "question" : "questions"} left today.`
              : "You have used today’s free questions. You will see the price before a set starts."}
          </p>
        ) : null}
        <button type="submit" className="btn-primary mt-1 w-full lg:col-start-1" disabled={busy || !subject}>
          {busy ? "Building your set…" : "Start practice"}
        </button>
      </form>
      {dialog}
    </>
  );
}
