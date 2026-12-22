"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { unwrap } from "@/lib/api/client";
import { formatDate, STATUS_NAMES } from "@/lib/admin/format";
import { BULK_LIMIT, filtersFromSearch, filtersToQuery, filtersToSearch, type QuestionFilters } from "@/lib/admin/question-filters";
import { ACTION_TARGET, canReview, canWrite } from "@/lib/admin/roles";
import type { AdminQuestionSummary, QuestionStatus, QuestionTransitionOutcome } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { ConfirmDialog, NoteDialog } from "./dialogs";
import { ErrorNote, errorMessage, Loading, PageTitle, StatusPill, TableBox, TD, TH } from "./ui";
import { useCatalogue } from "./use-admin-catalogue";

type List = { status: "loading" | "ready" | "error"; items: AdminQuestionSummary[]; nextCursor?: string; message?: string; loadingMore?: boolean };
type BulkAction = "submit" | "publish" | "sendBack" | "retire";
type BulkResult = { action: BulkAction; outcomes: (QuestionTransitionOutcome & { excerpt: string })[] };

const BULK_LABEL: Record<BulkAction, string> = { submit: "Submit for review", publish: "Publish", sendBack: "Send back", retire: "Retire" };
const BULK_DONE: Record<BulkAction, string> = { submit: "sent for review", publish: "published", sendBack: "sent back", retire: "retired" };

/** Every question in the bank, in any status, with filters and actions on several at once. */
export function QuestionList() {
  const { roles } = useStaff();
  const catalogue = useCatalogue();
  const search = useSearchParams();
  const [filters, setFilters] = useState<QuestionFilters>(() => filtersFromSearch(new URLSearchParams(search.toString())));
  // The text box is separate so the list waits for a pause in typing.
  const [text, setText] = useState(filters.q);
  const [list, setList] = useState<List>({ status: "loading", items: [] });
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dialog, setDialog] = useState<BulkAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [bulkError, setBulkError] = useState<string | null>(null);
  const [result, setResult] = useState<BulkResult | null>(null);
  const run = useRef(0);

  useEffect(() => {
    const id = setTimeout(() => setFilters((f) => (f.q === text ? f : { ...f, q: text })), 350);
    return () => clearTimeout(id);
  }, [text]);

  const load = useCallback(
    async (cursor?: string) => {
      const mine = ++run.current;
      if (cursor) setList((l) => ({ ...l, loadingMore: true }));
      else setList((l) => ({ ...l, status: l.items.length ? "ready" : "loading", message: undefined }));
      try {
        const page = await unwrap(api.GET("/v1/admin/questions", { params: { query: { ...filtersToQuery(filters), limit: 50, ...(cursor ? { cursor } : {}) } } }));
        if (mine !== run.current) return;
        setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
      } catch (err) {
        if (mine !== run.current) return;
        setList((l) => (cursor ? { ...l, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
      }
    },
    [filters],
  );

  useEffect(() => {
    setSelected(new Set());
    window.history.replaceState(null, "", `/admin/questions${filtersToSearch(filters)}`);
    void load();
  }, [filters, load]);

  const subjects = catalogue.status === "ready" ? catalogue.data.subjects : [];
  const exams = catalogue.status === "ready" ? catalogue.data.exams : [];
  const allSelected = list.items.length > 0 && list.items.every((q) => selected.has(q.id));
  const bulkActions: BulkAction[] = [...(canWrite(roles) ? (["submit"] as const) : []), ...(canReview(roles) ? (["publish", "sendBack", "retire"] as const) : [])];

  function toggle(id: string) {
    setSelected((s) => {
      const next = new Set(s);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  async function runBulk(action: BulkAction, note?: string) {
    setBusy(true);
    setBulkError(null);
    const ids = list.items.filter((q) => selected.has(q.id)).map((q) => q.id);
    try {
      const reply = await unwrap(api.POST("/v1/admin/questions/bulk-transition", { body: { ids, to: ACTION_TARGET[action], ...(note ? { note } : {}) } }));
      const excerpts = new Map(list.items.map((q) => [q.id, q.stemExcerpt]));
      setResult({ action, outcomes: reply.results.map((r) => ({ ...r, excerpt: excerpts.get(r.id) ?? r.id })) });
      setDialog(null);
      setSelected(new Set());
      void load();
    } catch (err) {
      setBulkError(errorMessage(err));
    }
    setBusy(false);
  }

  const set = <K extends keyof QuestionFilters>(key: K, value: QuestionFilters[K]) => setFilters((f) => ({ ...f, [key]: value }));
  const failed = result?.outcomes.filter((o) => !o.ok) ?? [];
  const moved = (result?.outcomes.length ?? 0) - failed.length;

  return (
    <>
      <PageTitle
        title="Questions"
        action={
          canWrite(roles) ? (
            <Link href="/admin/questions/new" className="btn-primary btn-sm">
              New question
            </Link>
          ) : undefined
        }
      >
        Most recently changed first.
      </PageTitle>

      <form className="mt-4 grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6" role="search" aria-label="Filter questions" onSubmit={(e) => e.preventDefault()}>
        <div className="col-span-2 sm:col-span-3 lg:col-span-2">
          <label htmlFor="filter-q" className="label">
            Search the text
          </label>
          <input id="filter-q" type="search" className="field" value={text} onChange={(e) => setText(e.target.value)} placeholder="Two letters or more" maxLength={200} />
        </div>
        <div>
          <label htmlFor="filter-status" className="label">
            Status
          </label>
          <select id="filter-status" className="field" value={filters.status} onChange={(e) => set("status", e.target.value as QuestionStatus | "")}>
            <option value="">Any status</option>
            {(Object.keys(STATUS_NAMES) as QuestionStatus[]).map((s) => (
              <option key={s} value={s}>
                {STATUS_NAMES[s]}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="filter-subject" className="label">
            Subject
          </label>
          <select id="filter-subject" className="field" value={filters.subject} onChange={(e) => set("subject", e.target.value)}>
            <option value="">Any subject</option>
            {filters.subject && !subjects.some((s) => s.slug === filters.subject) ? <option value={filters.subject}>{filters.subject}</option> : null}
            {subjects.map((s) => (
              <option key={s.slug} value={s.slug}>
                {s.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="filter-exam" className="label">
            Exam
          </label>
          <select id="filter-exam" className="field" value={filters.exam} onChange={(e) => set("exam", e.target.value)}>
            <option value="">Any exam</option>
            {filters.exam && !exams.some((x) => x.code === filters.exam) ? <option value={filters.exam}>{filters.exam}</option> : null}
            {exams.map((x) => (
              <option key={x.code} value={x.code}>
                {x.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="filter-year" className="label">
            Year
          </label>
          <input id="filter-year" className="field" inputMode="numeric" value={filters.year} onChange={(e) => set("year", e.target.value.replace(/\D/g, "").slice(0, 4))} placeholder="Any" />
        </div>
        <label className="col-span-2 flex min-h-11 cursor-pointer items-center gap-2 text-sm font-semibold sm:col-span-3 lg:col-span-6">
          <input type="checkbox" className="size-5" checked={filters.mine} onChange={(e) => set("mine", e.target.checked)} />
          Only questions I wrote
        </label>
      </form>

      {result ? (
        <section className="card mt-4" data-testid="bulk-result" aria-labelledby="bulk-result-heading">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <h2 id="bulk-result-heading" className="title-section" role="status">
              {moved} {moved === 1 ? "question" : "questions"} {BULK_DONE[result.action]}
              {failed.length ? `, ${failed.length} could not be` : ""}.
            </h2>
            <button type="button" className="btn-ghost btn-sm" onClick={() => setResult(null)}>
              Dismiss
            </button>
          </div>
          {failed.length ? (
            <ul className="mt-2 grid gap-2 text-sm">
              {failed.map((o) => (
                <li key={o.id} className="rounded-field bg-wrong-tint p-3" data-testid="bulk-failure">
                  <Link href={`/admin/questions/${o.id}`} className="font-semibold break-words text-ink underline" dir="auto">
                    {o.excerpt}
                  </Link>
                  <span className="mt-0.5 block font-semibold text-wrong">{o.error?.message ?? "It could not be moved."}</span>
                </li>
              ))}
            </ul>
          ) : null}
        </section>
      ) : null}

      {bulkActions.length > 0 && selected.size > 0 ? (
        <div className="sticky top-2 z-10 mt-4 flex flex-wrap items-center gap-2 rounded-row bg-lavender-tint p-2.5" data-testid="bulk-bar" role="group" aria-label="Actions on the selected questions">
          <span className="px-1.5 text-sm font-bold">{selected.size} selected</span>
          {bulkActions.map((a) => (
            <button
              key={a}
              type="button"
              className="btn-secondary btn-sm"
              disabled={busy || selected.size > BULK_LIMIT}
              onClick={() => {
                setBulkError(null);
                setDialog(a);
              }}
            >
              {BULK_LABEL[a]}
            </button>
          ))}
          <button type="button" className="btn-ghost btn-sm" onClick={() => setSelected(new Set())}>
            Clear
          </button>
          {selected.size > BULK_LIMIT ? <span className="text-13 font-semibold text-wrong">At most {BULK_LIMIT} at a time.</span> : null}
        </div>
      ) : null}

      {list.status === "loading" ? <Loading /> : null}
      {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {list.status === "ready" && list.items.length === 0 ? (
        <p className="card mt-4 text-sm text-muted" data-testid="questions-empty">
          No questions match these filters.
        </p>
      ) : null}
      {list.status === "ready" && list.items.length > 0 ? (
        <>
          <TableBox label="Questions">
            <table className="w-full min-w-[46rem] border-collapse" data-testid="questions">
              <thead>
                <tr>
                  {bulkActions.length > 0 ? (
                    <th scope="col" className={`${TH} w-10`}>
                      <input
                        type="checkbox"
                        className="size-5"
                        aria-label="Select every question shown"
                        checked={allSelected}
                        onChange={(e) => setSelected(e.target.checked ? new Set(list.items.map((q) => q.id)) : new Set())}
                      />
                    </th>
                  ) : null}
                  <th scope="col" className={TH}>Question</th>
                  <th scope="col" className={TH}>Subject and topic</th>
                  <th scope="col" className={TH}>Exam</th>
                  <th scope="col" className={TH}>Status</th>
                  <th scope="col" className={TH}>Written by</th>
                  <th scope="col" className={TH}>Changed</th>
                </tr>
              </thead>
              <tbody>
                {list.items.map((q) => (
                  <tr key={q.id} data-testid="question-row" className={selected.has(q.id) ? "bg-lavender-tint/50" : undefined}>
                    {bulkActions.length > 0 ? (
                      <td className={TD}>
                        <input type="checkbox" className="size-5" aria-label={`Select: ${q.stemExcerpt}`} checked={selected.has(q.id)} onChange={() => toggle(q.id)} />
                      </td>
                    ) : null}
                    <th scope="row" className={`${TD} max-w-[26rem] text-start font-medium`}>
                      <Link href={`/admin/questions/${q.id}`} className="line-clamp-2 break-words text-ink underline" dir="auto">
                        {q.stemExcerpt}
                      </Link>
                    </th>
                    <td className={TD}>
                      <span className="font-semibold">{q.subjectName}</span>
                      <span className="block text-xs text-muted">{q.topicName ?? "No topic yet"}</span>
                    </td>
                    <td className={`${TD} whitespace-nowrap`}>
                      {q.examCode ? <span className="uppercase">{q.examCode}</span> : <span className="text-muted">Any</span>}
                      {q.year ? ` ${q.year}` : ""}
                    </td>
                    <td className={TD}>
                      <StatusPill status={q.status} />
                    </td>
                    <td className={`${TD} whitespace-nowrap`}>{q.createdByName ?? (q.isSample ? "Sample set" : "—")}</td>
                    <td className={`${TD} whitespace-nowrap text-muted`}>{formatDate(q.updatedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableBox>
          {list.message ? <ErrorNote message={list.message} /> : null}
          {list.nextCursor ? (
            <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={list.loadingMore} onClick={() => void load(list.nextCursor)}>
              {list.loadingMore ? "Loading…" : "Load more"}
            </button>
          ) : null}
        </>
      ) : null}

      <NoteDialog
        open={dialog === "sendBack"}
        title={`Send ${selected.size} ${selected.size === 1 ? "question" : "questions"} back?`}
        busy={busy}
        error={bulkError}
        onCancel={() => setDialog(null)}
        onSubmit={(note) => void runBulk("sendBack", note)}
      />
      <ConfirmDialog
        open={dialog !== null && dialog !== "sendBack"}
        title={dialog ? `${BULK_LABEL[dialog]}: ${selected.size} ${selected.size === 1 ? "question" : "questions"}?` : ""}
        confirmLabel={dialog ? BULK_LABEL[dialog] : ""}
        busy={busy}
        error={bulkError}
        onCancel={() => setDialog(null)}
        onConfirm={() => dialog && void runBulk(dialog)}
      >
        Each question is judged on its own. Any that cannot be moved are listed afterwards with the reason.
      </ConfirmDialog>
    </>
  );
}
