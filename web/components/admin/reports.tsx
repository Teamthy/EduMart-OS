"use client";

import Link from "next/link";
import { useCallback, useEffect, useId, useState, type FormEvent } from "react";
import { RichText } from "@/components/rich-text";
import { unwrap, type ReportStatus } from "@/lib/api/client";
import { formatDateTime, STATUS_NAMES } from "@/lib/admin/format";
import type { AdminQuestionReport } from "@/lib/admin/types";
import { reasonLabel, tidyExcerpt } from "@/lib/reports";
import { api } from "@/lib/session";
import { Modal } from "./modal";
import { ErrorNote, errorMessage, Loading, PageTitle } from "./ui";

type List = { status: "loading" | "ready" | "error"; items: AdminQuestionReport[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const TABS: { value: ReportStatus; label: string }[] = [
  { value: "open", label: "Waiting" },
  { value: "resolved", label: "Fixed" },
  { value: "rejected", label: "No change" },
];

/** Students' reports of problems with questions: the waiting ones oldest first, and the answers given. */
export function Reports() {
  const [tab, setTab] = useState<ReportStatus>("open");
  const [list, setList] = useState<List>({ status: "loading", items: [] });
  const [answering, setAnswering] = useState<AdminQuestionReport | null>(null);
  const [notice, setNotice] = useState("");

  const load = useCallback(
    async (cursor?: string) => {
      if (cursor) setList((l) => ({ ...l, loadingMore: true }));
      else setList({ status: "loading", items: [] });
      try {
        const page = await unwrap(api.GET("/v1/admin/reports", { params: { query: { status: tab, limit: 20, ...(cursor ? { cursor } : {}) } } }));
        setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
      } catch (err) {
        setList((l) => (cursor ? { ...l, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
      }
    },
    [tab],
  );
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <>
      <PageTitle title="Reports">Problems students have reported with questions. The student reads your answer, so write it to them.</PageTitle>
      <div role="group" aria-label="Show" className="mt-4 flex flex-wrap gap-2">
        {TABS.map((t) => (
          <button
            key={t.value}
            type="button"
            aria-pressed={tab === t.value}
            onClick={() => {
              setNotice("");
              setTab(t.value);
            }}
            className={`min-h-11 rounded-full border px-4 text-sm font-semibold ${tab === t.value ? "border-ink bg-ink text-white" : "border-border bg-white text-ink"}`}
          >
            {t.label}
          </button>
        ))}
      </div>
      <p role="status" className={notice ? "alert-info mt-4" : "sr-only"}>
        {notice}
      </p>
      {list.status === "loading" ? <Loading /> : null}
      {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {list.status === "ready" && list.items.length === 0 ? (
        <p className="card mt-4 text-sm text-muted" data-testid="reports-empty">
          {tab === "open" ? "No reports are waiting for an answer." : "Nothing here yet."}
        </p>
      ) : null}
      {list.status === "ready" && list.items.length > 0 ? (
        <ul className="mt-4 flex flex-col gap-2.5" data-testid="reports">
          {list.items.map((r) => (
            <li key={r.id} className="card flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted">
                <span className="tag">{reasonLabel(r.reason)}</span>
                <span>
                  {r.subjectName} · {r.reporterName ?? "A former student"} · {formatDateTime(r.createdAt)}
                </span>
                {r.status === "open" && r.openForQuestion > 1 ? <span className="badge">{r.openForQuestion} reports on this question</span> : null}
              </div>
              <RichText source={tidyExcerpt(r.questionExcerpt)} lang={r.questionLang} dir={r.questionDir} className="font-medium break-words" />
              <p className="text-xs text-muted">
                The question is {STATUS_NAMES[r.questionStatus].toLowerCase()}.{" "}
                <Link href={`/admin/questions/${r.questionId}`} className="font-semibold text-violet underline">
                  Open the question
                </Link>
              </p>
              {r.note ? (
                <p className="rounded-field bg-ground p-3 text-sm break-words" dir="auto">
                  {r.note}
                </p>
              ) : null}
              {r.status === "open" ? (
                <button type="button" className="btn-primary btn-sm self-start" onClick={() => setAnswering(r)}>
                  Answer
                </button>
              ) : (
                <p className="text-sm">
                  <span className="block text-xs font-bold text-muted">
                    Answered by {r.resolverName ?? "a former member of staff"}
                    {r.resolvedAt ? ` · ${formatDateTime(r.resolvedAt)}` : ""}
                  </span>
                  {r.resolution}
                </p>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      {list.status === "ready" && list.message ? <ErrorNote message={list.message} /> : null}
      {list.status === "ready" && list.nextCursor ? (
        <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={list.loadingMore} onClick={() => void load(list.nextCursor)}>
          {list.loadingMore ? "Loading…" : "Load more"}
        </button>
      ) : null}
      <AnswerDialog
        report={answering}
        onClose={() => setAnswering(null)}
        onDone={(done) => {
          setAnswering(null);
          setList((l) => ({ ...l, items: l.items.filter((r) => r.id !== done.id) }));
          setNotice(`Answer sent to ${done.reporterName ?? "the student"}.`);
        }}
      />
    </>
  );
}

function AnswerDialog({ report, onClose, onDone }: { report: AdminQuestionReport | null; onClose: () => void; onDone: (r: AdminQuestionReport) => void }) {
  const id = useId();
  const [outcome, setOutcome] = useState<"resolved" | "rejected">("resolved");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    setOutcome("resolved");
    setText("");
    setError(null);
  }, [report?.id]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!report) return;
    if (!text.trim()) {
      setError("Write a short answer for the student.");
      document.getElementById(`${id}-text`)?.focus();
      return;
    }
    setBusy(true);
    setError(null);
    try {
      onDone(await unwrap(api.POST("/v1/admin/reports/{reportId}/resolve", { params: { path: { reportId: report.id } }, body: { outcome, resolution: text.trim() } })));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open={report !== null} onClose={onClose} labelledBy={id}>
      <form className="flex flex-col gap-3 p-5" onSubmit={(e) => void submit(e)} noValidate>
        <h2 id={id} className="font-display text-xl font-bold">
          Answer this report
        </h2>
        <p className="text-13 text-muted">Change the question first if it needs it. Answering does not edit the question.</p>
        <fieldset className="min-w-0">
          <legend className="label">What did you find?</legend>
          <div className="flex flex-col gap-1.5">
            <label className="choice min-h-12 text-15">
              <input type="radio" name={`${id}-outcome`} checked={outcome === "resolved"} onChange={() => setOutcome("resolved")} className="size-5 shrink-0 accent-violet" />
              The student was right — it is fixed
            </label>
            <label className="choice min-h-12 text-15">
              <input type="radio" name={`${id}-outcome`} checked={outcome === "rejected"} onChange={() => setOutcome("rejected")} className="size-5 shrink-0 accent-violet" />
              The question is correct as it stands
            </label>
          </div>
        </fieldset>
        <div>
          <label htmlFor={`${id}-text`} className="label">
            Your answer to the student
          </label>
          <textarea
            id={`${id}-text`}
            className="field py-3"
            rows={4}
            maxLength={1000}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setError(null);
            }}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? `${id}-error` : undefined}
          />
          {error ? (
            <p id={`${id}-error`} role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {error}
            </p>
          ) : null}
        </div>
        <div className="mt-1 flex flex-wrap justify-end gap-2">
          <button type="button" className="btn-secondary btn-sm" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className="btn-primary btn-sm" disabled={busy}>
            {busy ? "Sending…" : "Send answer"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
