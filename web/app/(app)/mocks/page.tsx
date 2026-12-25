"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/icons";
import { MockBuilder } from "@/components/mock/mock-builder";
import { isStaff } from "@/lib/admin/roles";
import { unwrap, type MockExamSummary } from "@/lib/api/client";
import { formatScore } from "@/lib/format";
import { api, useSession } from "@/lib/session";

type History = { status: "loading" | "ready" | "error"; items: MockExamSummary[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const dateFormat = new Intl.DateTimeFormat("en-NG", { day: "numeric", month: "short", year: "numeric" });

export default function MocksPage() {
  const session = useSession();
  const [history, setHistory] = useState<History>({ status: "loading", items: [] });

  const load = useCallback(async (cursor?: string) => {
    if (cursor) setHistory((h) => ({ ...h, loadingMore: true }));
    try {
      const page = await unwrap(api.GET("/v1/mock-exams", { params: { query: cursor ? { cursor } : {} } }));
      setHistory((h) => ({ status: "ready", items: cursor ? [...h.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
    } catch (err) {
      const message = err instanceof Error ? err.message : "Something went wrong.";
      setHistory((h) => (cursor ? { ...h, loadingMore: false, message } : { status: "error", items: [], message }));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  if (session.status !== "ready") return null;
  const { profile } = session;
  const running = history.items.find((m) => m.status === "in_progress");
  const past = history.items.filter((m) => m.status !== "in_progress");

  return (
    <>
      <h1 className="title-page">Mock exams</h1>
      <p className="mt-1 text-sm text-muted">Timed like the real exam. Answers are shown only after you submit.</p>

      {history.status === "loading" ? (
        <p className="mt-5 flex items-center gap-3 text-muted" role="status">
          <span aria-hidden className="spinner" />
          Loading…
        </p>
      ) : running ? (
        <ContinueCard exam={running} />
      ) : profile.targetExam ? (
        <MockBuilder examCode={profile.targetExam} savedSubjectIds={profile.subjectIds} staff={isStaff(profile.roles)} onConflict={() => void load()} />
      ) : null}

      {history.status !== "loading" ? (
        <section className="mt-8 lg:max-w-xl" aria-labelledby="history-heading">
          <h2 id="history-heading" className="title-section">
            Your past mock exams
          </h2>
          {history.status === "error" ? (
            <p role="alert" className="alert-error mt-2.5">
              {history.message}
            </p>
          ) : past.length === 0 ? (
            <p className="card mt-2.5 text-sm text-muted" data-testid="history-empty">
              You have not finished a mock exam yet. Your results will be kept here.
            </p>
          ) : (
            <ul className="mt-2.5 grid gap-2" data-testid="history">
              {past.map((m) => (
                <li key={m.id}>
                  <Link href={`/mock/${m.id}`} className="row justify-between py-2.5">
                    <span className="min-w-0">
                      <span className="line-clamp-2 text-15 font-semibold">{m.subjectNames.join(", ")}</span>
                      <span className="block text-xs text-muted">
                        {dateFormat.format(new Date(m.startedAt))} · {m.mode === "sitting" ? "Full sitting" : "One subject"}
                        {m.status === "auto_submitted" ? " · Time ran out" : ""}
                      </span>
                    </span>
                    <span className="flex shrink-0 items-center gap-1">
                      <span className="font-display text-17 font-bold">
                        {formatScore(m.score ?? 0)} <span className="font-sans text-xs font-semibold text-muted">/ {formatScore(m.maxScore ?? 0)}</span>
                      </span>
                      <Icon name="chevron" size={18} />
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
          {history.nextCursor ? (
            <button type="button" className="btn-secondary mt-3 w-full" disabled={history.loadingMore} onClick={() => void load(history.nextCursor)}>
              {history.loadingMore ? "Loading…" : "Load more"}
            </button>
          ) : null}
        </section>
      ) : null}
    </>
  );
}

/**
 * The exam still running. The list does not carry the server's clock, so the time left here is
 * drawn from the device's and said to be approximate; the exam screen itself uses the server's.
 */
function ContinueCard({ exam }: { exam: MockExamSummary }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 15_000);
    return () => clearInterval(id);
  }, []);
  const deadline = Date.parse(exam.deadlineAt);
  const length = deadline - Date.parse(exam.startedAt);
  const minutes = Math.ceil(Math.min(Math.max(0, deadline - now), length) / 60_000);
  return (
    <section className="mt-5 flex flex-col gap-2 rounded-hero bg-orange p-4.5 lg:max-w-xl" aria-labelledby="continue-heading" data-testid="continue">
      <h2 id="continue-heading" className="font-display text-22 leading-tight font-bold">
        Continue your mock exam
      </h2>
      <p className="text-sm text-ink-soft">{exam.subjectNames.join(", ")}</p>
      <p className="flex items-center gap-1.5 text-sm font-semibold">
        <Icon name="clock" size={18} />
        {minutes > 1 ? `About ${minutes} minutes left` : minutes === 1 ? "About a minute left" : "Time is almost up"}. The clock is running.
      </p>
      <Link href={`/mock/${exam.id}`} className="btn-primary mt-1.5">
        Continue
      </Link>
    </section>
  );
}
