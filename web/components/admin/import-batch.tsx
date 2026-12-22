"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { unwrap } from "@/lib/api/client";
import { formatDateTime, IMPORT_STATUS_NAMES, importableRows, similarityPercent } from "@/lib/admin/format";
import { isAdmin } from "@/lib/admin/roles";
import type { ImportBatch, ImportRow } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { ConfirmDialog } from "./dialogs";
import { ErrorNote, errorMessage, Loading, StatusPill, TableBox, TD, TH } from "./ui";

type Tab = "all" | "errors" | "duplicates" | "valid";
type Rows = { status: "loading" | "ready" | "error"; items: ImportRow[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const ROW_STATUS: Record<ImportRow["status"], { label: string; tone: string }> = {
  valid: { label: "Valid", tone: "bg-correct-tint text-correct" },
  error: { label: "Error", tone: "bg-wrong-tint text-wrong" },
  duplicate: { label: "Duplicate", tone: "bg-notice-tint text-notice" },
};

function RowDetails({ row }: { row: ImportRow }) {
  return (
    <div className="grid gap-1.5">
      {row.errors.length > 0 ? (
        <ul className="grid gap-1" data-testid="row-errors">
          {row.errors.map((e, i) => (
            <li key={i}>
              <code className="rounded bg-wrong-tint px-1 py-0.5 text-xs font-semibold text-wrong">{e.field}</code> {e.message}
            </li>
          ))}
        </ul>
      ) : null}
      {row.duplicateOf ? (
        <p data-testid="row-duplicate">
          {row.duplicateOf.similarity >= 1 ? "The same text as" : `${similarityPercent(row.duplicateOf.similarity)} similar to`}{" "}
          <Link href={`/admin/questions/${row.duplicateOf.id}`} className="text-ink underline" dir="auto">
            {row.duplicateOf.stemExcerpt || "a question in the bank"}
          </Link>{" "}
          {row.duplicateOf.status ? <StatusPill status={row.duplicateOf.status} /> : null}
        </p>
      ) : null}
      {row.duplicateOfRow ? <p data-testid="row-duplicate">The same question as row {row.duplicateOfRow} of this file.</p> : null}
      {row.questionId ? (
        <p>
          <Link href={`/admin/questions/${row.questionId}`} className="font-semibold text-violet underline">
            Open the draft
          </Link>
        </p>
      ) : null}
      {row.errors.length === 0 && !row.duplicateOf && !row.duplicateOfRow && !row.questionId ? <span className="text-muted">Ready to import</span> : null}
    </div>
  );
}

/** One uploaded file: what was found in it, row by row, and the button that turns it into drafts. */
export function ImportBatchView({ id }: { id: string }) {
  const { profile, roles } = useStaff();
  const [batch, setBatch] = useState<ImportBatch>();
  const [tab, setTab] = useState<Tab>("all");
  const [rows, setRows] = useState<Rows>({ status: "loading", items: [] });
  const [includeDuplicates, setIncludeDuplicates] = useState(false);
  const [dialog, setDialog] = useState<"commit" | "discard" | null>(null);
  const [busy, setBusy] = useState(false);
  const [dialogError, setDialogError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const run = useRef(0);

  const load = useCallback(
    async (cursor?: string) => {
      const mine = ++run.current;
      if (cursor) setRows((r) => ({ ...r, loadingMore: true }));
      else setRows({ status: "loading", items: [] });
      try {
        const page = await unwrap(api.GET("/v1/admin/imports/{importId}", { params: { path: { importId: id }, query: { rows: tab, limit: 50, ...(cursor ? { cursor } : {}) } } }));
        if (mine !== run.current) return;
        setBatch(page.batch);
        setRows((r) => ({ status: "ready", items: cursor ? [...r.items, ...page.rows] : page.rows, nextCursor: page.nextCursor }));
      } catch (err) {
        if (mine !== run.current) return;
        setRows((r) => (cursor ? { ...r, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
      }
    },
    [id, tab],
  );
  useEffect(() => {
    void load();
  }, [load]);

  async function act(kind: "commit" | "discard") {
    setBusy(true);
    setDialogError(null);
    try {
      const next =
        kind === "commit"
          ? await unwrap(api.POST("/v1/admin/imports/{importId}/commit", { params: { path: { importId: id } }, body: { includeDuplicates } }))
          : await unwrap(api.POST("/v1/admin/imports/{importId}/discard", { params: { path: { importId: id } } }));
      setBatch(next);
      setDialog(null);
      setDone(kind === "commit" ? `${next.importedRows} ${next.importedRows === 1 ? "question was" : "questions were"} imported as drafts.` : "This file was discarded. Nothing was imported.");
      void load();
    } catch (err) {
      setDialogError(errorMessage(err));
    }
    setBusy(false);
  }

  if (!batch && rows.status === "loading") return <Loading />;
  if (!batch) {
    return (
      <>
        <ErrorNote message={rows.message ?? "Something went wrong."} onRetry={() => void load()} />
        <p className="mt-4">
          <Link href="/admin/imports" className="font-semibold text-violet underline">
            Back to imports
          </Link>
        </p>
      </>
    );
  }

  const mayDecide = isAdmin(roles) || batch.createdBy?.id === profile.id;
  const count = importableRows(batch.counts, includeDuplicates);
  const tabs: { value: Tab; label: string; count: number }[] = [
    { value: "all", label: "All", count: batch.counts.total },
    { value: "errors", label: "Errors", count: batch.counts.error },
    { value: "duplicates", label: "Duplicates", count: batch.counts.duplicate },
    { value: "valid", label: "Valid", count: batch.counts.valid },
  ];

  return (
    <>
      <p>
        <Link href="/admin/imports" className="inline-flex min-h-11 items-center text-sm font-semibold text-violet underline">
          ← Imports
        </Link>
      </p>
      <header className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h1 className="title-page break-all">{batch.filename}</h1>
        <span className="tag" data-testid="batch-status" data-status={batch.status}>
          {IMPORT_STATUS_NAMES[batch.status]}
        </span>
      </header>
      <p className="mt-1 text-13 text-muted">
        Uploaded by {batch.createdBy?.firstName ?? "someone no longer here"} · {formatDateTime(batch.createdAt)}
      </p>

      <dl className="mt-4 grid grid-cols-2 gap-2.5 sm:grid-cols-4" data-testid="batch-counts">
        {[
          ["Rows", batch.counts.total, "bg-white", "total"],
          ["Valid", batch.counts.valid, "bg-mint", "valid"],
          ["Errors", batch.counts.error, "bg-pink", "error"],
          ["Duplicates", batch.counts.duplicate, "bg-orange", "duplicate"],
        ].map(([label, value, tone, key]) => (
          <div key={key} className={`flex flex-col-reverse gap-1 rounded-row p-4 ${tone}`}>
            <dt className="text-13 font-semibold">{label}</dt>
            <dd className="font-display text-3xl leading-none font-bold" data-testid={`count-${key}`}>
              {value}
            </dd>
          </div>
        ))}
      </dl>

      <div aria-live="polite">
        {done ? (
          <p role="status" className="mt-4 rounded-field bg-correct-tint p-3 text-sm font-semibold text-correct" data-testid="import-done">
            {done}
          </p>
        ) : null}
      </div>

      {batch.status === "preview" ? (
        <section className="card mt-4" aria-labelledby="commit-heading" data-testid="commit">
          <h2 id="commit-heading" className="title-section">
            Import this file
          </h2>
          {mayDecide ? (
            <>
              <p className="mt-1 text-sm text-muted">Valid rows become draft questions written by you. Rows with errors are left out; fix them in the file and upload it again.</p>
              {batch.counts.duplicate > 0 ? (
                <label className="mt-2 flex min-h-11 cursor-pointer items-center gap-2 text-sm font-semibold">
                  <input type="checkbox" className="size-5" checked={includeDuplicates} onChange={(e) => setIncludeDuplicates(e.target.checked)} />
                  Include the {batch.counts.duplicate} likely {batch.counts.duplicate === 1 ? "duplicate" : "duplicates"}
                </label>
              ) : null}
              <div className="mt-3 flex flex-wrap gap-2">
                <button
                  type="button"
                  className="btn-primary"
                  disabled={count === 0}
                  onClick={() => {
                    setDialogError(null);
                    setDialog("commit");
                  }}
                >
                  Import {count} {count === 1 ? "question" : "questions"} as drafts
                </button>
                <button
                  type="button"
                  className="btn-secondary"
                  onClick={() => {
                    setDialogError(null);
                    setDialog("discard");
                  }}
                >
                  Discard
                </button>
              </div>
              {count === 0 ? <p className="mt-2 text-13 text-muted">There is nothing to import from this file.</p> : null}
            </>
          ) : (
            <p className="mt-1 text-sm text-muted">Only the person who uploaded this file, or an admin, can import or discard it.</p>
          )}
        </section>
      ) : null}
      {batch.status === "committed" ? (
        <p className="card mt-4 text-sm" data-testid="committed">
          {batch.importedRows} {batch.importedRows === 1 ? "row of this file has" : "rows of this file have"} become draft questions.{" "}
          <Link href="/admin/questions?mine=1&status=draft" className="font-semibold text-violet underline">
            See my drafts
          </Link>
        </p>
      ) : null}

      <div className="mt-6 flex flex-wrap gap-1.5" role="group" aria-label="Rows to show">
        {tabs.map((t) => (
          <button
            key={t.value}
            type="button"
            aria-pressed={tab === t.value}
            onClick={() => setTab(t.value)}
            className={`min-h-11 rounded-full border px-4 text-sm font-semibold ${tab === t.value ? "border-ink bg-ink text-white" : "border-border bg-white text-ink"}`}
          >
            {t.label} ({t.count})
          </button>
        ))}
      </div>

      {rows.status === "loading" ? <Loading /> : null}
      {rows.status === "error" ? <ErrorNote message={rows.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {rows.status === "ready" && rows.items.length === 0 ? <p className="card mt-4 text-sm text-muted">No rows here.</p> : null}
      {rows.status === "ready" && rows.items.length > 0 ? (
        <>
          <TableBox label="Rows of the file">
            <table className="w-full min-w-[44rem] border-collapse" data-testid="import-rows">
              <thead>
                <tr>
                  <th scope="col" className={`${TH} text-end`}>Row</th>
                  <th scope="col" className={TH}>Question</th>
                  <th scope="col" className={TH}>Result</th>
                  <th scope="col" className={`${TH} w-2/5`}>Details</th>
                </tr>
              </thead>
              <tbody>
                {rows.items.map((row) => (
                  <tr key={row.rowNumber} data-testid="import-row" data-status={row.status}>
                    <th scope="row" className={`${TD} text-end font-semibold tabular-nums`}>{row.rowNumber}</th>
                    <td className={`${TD} max-w-[22rem]`}>
                      <span className="line-clamp-3 break-words" dir="auto">
                        {row.question.stem || <span className="text-muted">(no question text)</span>}
                      </span>
                      <span className="mt-0.5 block text-xs text-muted">
                        {[row.question.subject, row.question.topic, row.question.exam, row.question.year].filter(Boolean).join(" · ")}
                      </span>
                    </td>
                    <td className={TD}>
                      <span className={`inline-block rounded-full px-2.5 py-1 text-xs font-bold whitespace-nowrap ${ROW_STATUS[row.status].tone}`}>{ROW_STATUS[row.status].label}</span>
                    </td>
                    <td className={TD}>
                      <RowDetails row={row} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableBox>
          {rows.message ? <ErrorNote message={rows.message} /> : null}
          {rows.nextCursor ? (
            <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={rows.loadingMore} onClick={() => void load(rows.nextCursor)}>
              {rows.loadingMore ? "Loading…" : "Load more rows"}
            </button>
          ) : null}
        </>
      ) : null}

      <ConfirmDialog
        open={dialog === "commit"}
        title={`Import ${count} ${count === 1 ? "question" : "questions"}?`}
        confirmLabel="Import as drafts"
        busy={busy}
        error={dialogError}
        onCancel={() => setDialog(null)}
        onConfirm={() => void act("commit")}
      >
        They are added to the bank as drafts written by you. Students see nothing until each has been reviewed and published. This cannot be undone in one step.
        {batch.counts.error > 0 ? ` ${batch.counts.error} ${batch.counts.error === 1 ? "row with errors is" : "rows with errors are"} left out.` : ""}
        {batch.counts.duplicate > 0 && !includeDuplicates ? ` ${batch.counts.duplicate} likely ${batch.counts.duplicate === 1 ? "duplicate is" : "duplicates are"} left out.` : ""}
      </ConfirmDialog>
      <ConfirmDialog open={dialog === "discard"} title="Discard this file?" confirmLabel="Discard" busy={busy} error={dialogError} onCancel={() => setDialog(null)} onConfirm={() => void act("discard")}>
        Nothing from it will be imported. You can upload the file again later.
      </ConfirmDialog>
    </>
  );
}
