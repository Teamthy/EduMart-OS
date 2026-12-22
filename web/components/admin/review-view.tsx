"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { formatDateTime } from "@/lib/admin/format";
import { nextInQueue } from "@/lib/admin/queue";
import { canWrite, questionActions } from "@/lib/admin/roles";
import type { AdminQuestion, QuestionDuplicate } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { NoteDialog } from "./dialogs";
import { DuplicatesPanel } from "./duplicates";
import { QuestionPreview } from "./question-preview";
import { ErrorNote, errorMessage, Loading, StatusPill, type Loadable } from "./ui";

type State = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; question: AdminQuestion };

/**
 * One question from the queue, as the student will see it, with everything a reviewer needs to
 * decide. After a decision the next question in the queue opens.
 */
export function ReviewView({ id }: { id: string }) {
  const { profile, roles } = useStaff();
  const router = useRouter();
  const [state, setState] = useState<State>({ status: "loading" });
  const [queue, setQueue] = useState<string[]>();
  const [duplicates, setDuplicates] = useState<Loadable<QuestionDuplicate[]>>({ status: "loading" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ text: string; list: string[] } | null>(null);
  const [noteOpen, setNoteOpen] = useState(false);
  const [noteError, setNoteError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    unwrap(api.GET("/v1/admin/questions/{questionId}", { params: { path: { questionId: id } } })).then(
      (question) => !cancelled && setState({ status: "ready", question }),
      (err: unknown) => !cancelled && setState({ status: "error", message: errorMessage(err) }),
    );
    unwrap(api.GET("/v1/admin/questions/{questionId}/duplicates", { params: { path: { questionId: id } } })).then(
      (found) => !cancelled && setDuplicates({ status: "ready", data: found.data }),
      (err: unknown) => !cancelled && setDuplicates({ status: "error", message: errorMessage(err) }),
    );
    // The queue as it stands now says which question comes next.
    unwrap(api.GET("/v1/admin/questions", { params: { query: { status: "in_review", limit: 50 } } })).then(
      (page) => !cancelled && setQueue(page.data.map((q) => q.id)),
      () => !cancelled && setQueue([]),
    );
    return () => {
      cancelled = true;
    };
  }, [id]);

  if (state.status === "loading") return <Loading />;
  if (state.status === "error") {
    return (
      <>
        <ErrorNote message={state.message} />
        <p className="mt-4">
          <Link href="/admin/review" className="font-semibold text-violet underline">
            Back to the review queue
          </Link>
        </p>
      </>
    );
  }

  const { question } = state;
  const isAuthor = question.createdBy?.id === profile.id;
  const actions = questionActions(question.status, roles, isAuthor);
  const next = queue ? nextInQueue(queue, id) : undefined;
  const nextHref = next && next !== id ? `/admin/review/${next}` : "/admin/review";
  const waiting = queue?.filter((q) => q !== id).length ?? 0;

  async function decide(to: "published" | "draft", note?: string) {
    setBusy(true);
    setError(null);
    setNoteError(null);
    try {
      await unwrap(api.POST("/v1/admin/questions/{questionId}/transition", { params: { path: { questionId: id } }, body: { to, ...(note ? { note } : {}) } }));
      router.push(nextHref);
    } catch (err) {
      const noteProblem = err instanceof ApiError ? err.fields.note : undefined;
      if (to === "draft" && noteProblem) {
        setNoteError(noteProblem);
      } else {
        setNoteOpen(false);
        setError({ text: errorMessage(err), list: err instanceof ApiError ? err.problems.map((p) => p.message) : [] });
      }
      setBusy(false);
    }
  }

  return (
    <>
      <p>
        <Link href="/admin/review" className="inline-flex min-h-11 items-center text-sm font-semibold text-violet underline">
          ← Review queue
        </Link>
      </p>
      <header className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h1 className="title-page">Review</h1>
        <StatusPill status={question.status} />
        {queue ? (
          <span className="text-13 text-muted" data-testid="queue-left">
            {waiting === 0 ? "Nothing else is waiting" : `${waiting}${queue.length >= 50 ? "+" : ""} more waiting`}
          </span>
        ) : null}
      </header>
      <p className="mt-1 text-13 text-muted">
        {question.subjectName} · {question.topicName ?? "No topic"}
        {question.examCode ? ` · ${question.examCode.toUpperCase()}` : ""}
        {question.year ? ` ${question.year}` : ""} · Difficulty {question.difficulty} · Written by {question.createdBy?.firstName ?? "someone no longer here"} · Changed{" "}
        {formatDateTime(question.updatedAt)}
      </p>

      {error ? (
        <div role="alert" className="alert-error mt-4" data-testid="banner">
          <p>{error.text}</p>
          {error.list.length ? (
            <ul className="mt-1 list-disc ps-5 font-medium">
              {error.list.map((m) => (
                <li key={m}>{m}</li>
              ))}
            </ul>
          ) : null}
        </div>
      ) : null}
      {question.status !== "in_review" ? (
        <p className="alert-info mt-4">
          This question is not waiting for review. <Link href={`/admin/questions/${question.id}`} className="underline">Open it in the editor</Link>.
        </p>
      ) : null}

      <div className="mt-5 grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,22rem)]">
        <div className="min-w-0">
          <QuestionPreview stem={question.stem} options={question.options} explanation={question.explanation} lang={question.lang} dir={question.dir} passage={question.passage} />
          {question.status === "in_review" ? (
            <div className="mt-5 flex flex-wrap gap-2" data-testid="actions">
              {actions.includes("publish") ? (
                <button type="button" className="btn-primary" disabled={busy} onClick={() => void decide("published")}>
                  {busy ? "Working…" : "Publish"}
                </button>
              ) : null}
              {actions.includes("sendBack") ? (
                <button
                  type="button"
                  className="btn-secondary"
                  disabled={busy}
                  onClick={() => {
                    setNoteError(null);
                    setNoteOpen(true);
                  }}
                >
                  Send back
                </button>
              ) : null}
              {next && next !== id ? (
                <Link href={nextHref} className="btn-ghost">
                  Skip
                </Link>
              ) : null}
            </div>
          ) : null}
          {question.status === "in_review" && isAuthor && !actions.includes("publish") ? (
            <p className="mt-2 text-13 text-muted">You wrote this question, so another reviewer has to publish it.</p>
          ) : null}
        </div>

        <aside className="flex min-w-0 flex-col gap-4" aria-label="Details">
          <dl className="card grid gap-2 text-sm">
            <div>
              <dt className="text-xs font-bold text-muted">Source</dt>
              <dd className="break-words">{question.source}</dd>
            </div>
            <div>
              <dt className="text-xs font-bold text-muted">Licence</dt>
              <dd className="break-words">{question.licence}</dd>
            </div>
            <div>
              <dt className="text-xs font-bold text-muted">Language</dt>
              <dd>
                {question.lang} · {question.dir === "rtl" ? "right to left" : "left to right"}
              </dd>
            </div>
          </dl>
          <DuplicatesPanel state={duplicates} saved />
          {canWrite(roles) || question.status === "published" ? (
            <Link href={`/admin/questions/${question.id}`} className="btn-secondary btn-sm self-start">
              Open in the editor
            </Link>
          ) : null}
        </aside>
      </div>

      <NoteDialog open={noteOpen} title="Send this question back?" busy={busy} error={noteError} onCancel={() => setNoteOpen(false)} onSubmit={(note) => void decide("draft", note)} />
    </>
  );
}
