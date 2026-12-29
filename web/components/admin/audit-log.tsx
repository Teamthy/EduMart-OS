"use client";

import Link from "next/link";
import { Fragment, useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { unwrap } from "@/lib/api/client";
import { auditChanges, formatDateTime, isAccountId } from "@/lib/admin/format";
import type { AuditEntry } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH } from "./ui";

type Filters = { entityType: string; entityId: string; actorId: string };
type List = { status: "loading" | "ready" | "error"; items: AuditEntry[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const NONE: Filters = { entityType: "", entityId: "", actorId: "" };

function Changes({ entry }: { entry: AuditEntry }) {
  const changes = auditChanges(entry.before, entry.after);
  return (
    <div className="grid gap-2 text-13" data-testid="audit-changes">
      {changes.length === 0 ? (
        <p className="text-muted">Nothing was recorded as changed.</p>
      ) : (
        <dl className="grid gap-1.5">
          {changes.map((c) => (
            <div key={c.key} className="grid gap-x-3 sm:grid-cols-[10rem_minmax(0,1fr)]">
              <dt className="font-mono text-xs font-semibold text-muted">{c.key}</dt>
              <dd className="min-w-0 break-words whitespace-pre-wrap">
                {entry.before ? (
                  <>
                    <span className="text-wrong line-through decoration-1">{c.before}</span>
                    <span aria-hidden> → </span>
                    <span className="sr-only"> changed to </span>
                    <span className="font-semibold text-correct">{c.after}</span>
                  </>
                ) : (
                  // Something new has no "before": only what it was set to is worth showing.
                  c.after
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <p className="text-xs text-muted">
        Entry {entry.id} · Request <span className="font-mono">{entry.requestId}</span> · Entity <span className="font-mono break-all">{entry.entityId}</span>
        {entry.actorId ? (
          <>
            {" "}
            · Actor <span className="font-mono break-all">{entry.actorId}</span>
          </>
        ) : null}
      </p>
    </div>
  );
}

/** Who changed what, newest first. The log can only be read here; nothing in it can be edited. */
export function AuditLog() {
  const [draft, setDraft] = useState<Filters>(NONE);
  const [filters, setFilters] = useState<Filters>(NONE);
  const [actorError, setActorError] = useState<string | null>(null);
  const [list, setList] = useState<List>({ status: "loading", items: [] });
  const [open, setOpen] = useState<Set<number>>(new Set());
  const run = useRef(0);

  const load = useCallback(
    async (cursor?: string) => {
      const mine = ++run.current;
      if (cursor) setList((l) => ({ ...l, loadingMore: true }));
      else setList({ status: "loading", items: [] });
      try {
        const query = {
          ...(filters.entityType ? { entityType: filters.entityType } : {}),
          ...(filters.entityId ? { entityId: filters.entityId } : {}),
          ...(filters.actorId ? { actorId: filters.actorId } : {}),
          limit: 50,
          ...(cursor ? { cursor } : {}),
        };
        const page = await unwrap(api.GET("/v1/admin/audit-log", { params: { query } }));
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
    void load();
  }, [load]);

  function apply(event: FormEvent) {
    event.preventDefault();
    const next = { entityType: draft.entityType, entityId: draft.entityId.trim(), actorId: draft.actorId.trim().toLowerCase() };
    if (next.actorId && !isAccountId(next.actorId)) {
      setActorError("An account ID looks like 3f2b8c1e-5a4d-4c2b-9e1f-0a1b2c3d4e5f.");
      document.getElementById("audit-actor")?.focus();
      return;
    }
    setActorError(null);
    setFilters(next);
  }

  function filterBy(change: Partial<Filters>) {
    const next = { ...filters, ...change };
    setDraft(next);
    setFilters(next);
  }

  return (
    <>
      <PageTitle title="Audit log">Every change made in the admin area: who, under which role, and what was different afterwards. Newest first.</PageTitle>

      <form className="mt-4 grid gap-2.5 sm:grid-cols-2 lg:grid-cols-[12rem_minmax(0,1fr)_minmax(0,1fr)_auto]" role="search" aria-label="Filter the audit log" onSubmit={apply} noValidate>
        <div>
          <label htmlFor="audit-type" className="label">
            Kind of thing
          </label>
          <select id="audit-type" className="field" value={draft.entityType} onChange={(e) => setDraft((d) => ({ ...d, entityType: e.target.value }))}>
            <option value="">Anything</option>
            <option value="question">Question</option>
            <option value="import">Import</option>
            <option value="profile">Person (roles)</option>
            <option value="payment">Payment</option>
            <option value="wallet">Wallet</option>
            {draft.entityType && !["question", "import", "profile", "payment", "wallet"].includes(draft.entityType) ? <option value={draft.entityType}>{draft.entityType}</option> : null}
          </select>
        </div>
        <div>
          <label htmlFor="audit-entity" className="label">
            ID of the thing
          </label>
          <input id="audit-entity" className="field font-mono text-sm" value={draft.entityId} onChange={(e) => setDraft((d) => ({ ...d, entityId: e.target.value }))} maxLength={80} spellCheck={false} autoComplete="off" />
        </div>
        <div>
          <label htmlFor="audit-actor" className="label">
            Account ID of who did it
          </label>
          <input
            id="audit-actor"
            className="field font-mono text-sm"
            value={draft.actorId}
            onChange={(e) => {
              setDraft((d) => ({ ...d, actorId: e.target.value }));
              setActorError(null);
            }}
            spellCheck={false}
            autoComplete="off"
            aria-invalid={actorError ? true : undefined}
            aria-describedby={actorError ? "audit-actor-error" : undefined}
          />
          {actorError ? (
            <p id="audit-actor-error" className="mt-1 text-13 font-semibold text-wrong">
              {actorError}
            </p>
          ) : null}
        </div>
        <div className="flex items-end gap-2">
          <button type="submit" className="btn-primary btn-sm min-h-[3.125rem]!">
            Filter
          </button>
          <button
            type="button"
            className="btn-ghost btn-sm min-h-[3.125rem]!"
            onClick={() => {
              setDraft(NONE);
              setFilters(NONE);
              setActorError(null);
            }}
          >
            Clear
          </button>
        </div>
      </form>

      {list.status === "loading" ? <Loading /> : null}
      {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {list.status === "ready" && list.items.length === 0 ? <p className="card mt-4 text-sm text-muted">No entries match.</p> : null}
      {list.status === "ready" && list.items.length > 0 ? (
        <>
          <TableBox label="Audit log">
            <table className="w-full min-w-[46rem] border-collapse" data-testid="audit">
              <thead>
                <tr>
                  <th scope="col" className={TH}>When</th>
                  <th scope="col" className={TH}>Who</th>
                  <th scope="col" className={TH}>Role</th>
                  <th scope="col" className={TH}>Action</th>
                  <th scope="col" className={TH}>On</th>
                  <th scope="col" className={TH}>
                    <span className="sr-only">Details</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {list.items.map((e) => {
                  const expanded = open.has(e.id);
                  const summary = e.before ? auditChanges(e.before, e.after).find((c) => c.key === "status") : undefined;
                  return (
                    <Fragment key={e.id}>
                      <tr data-testid="audit-row" data-action={e.action}>
                        <td className={`${TD} whitespace-nowrap ${expanded ? "border-b-0" : ""}`}>{formatDateTime(e.createdAt)}</td>
                        <td className={`${TD} ${expanded ? "border-b-0" : ""}`}>
                          {e.actorId ? (
                            <button type="button" className="font-semibold text-ink underline" title="Show only this person's entries" onClick={() => filterBy({ actorId: e.actorId ?? "" })}>
                              {e.actorName ?? "Unknown"}
                            </button>
                          ) : (
                            <span className="text-muted">System</span>
                          )}
                        </td>
                        <td className={`${TD} ${expanded ? "border-b-0" : ""}`}>{e.actorRole}</td>
                        <td className={`${TD} ${expanded ? "border-b-0" : ""}`}>
                          <span className="font-mono text-13">{e.action}</span>
                          {summary ? (
                            <span className="block text-xs text-muted">
                              {summary.before} → {summary.after}
                            </span>
                          ) : null}
                        </td>
                        <td className={`${TD} ${expanded ? "border-b-0" : ""}`}>
                          {e.entityType === "question" ? (
                            <Link href={`/admin/questions/${e.entityId}`} className="inline-flex min-h-6 items-center text-ink underline">
                              question
                            </Link>
                          ) : e.entityType === "import" ? (
                            <Link href={`/admin/imports/${e.entityId}`} className="inline-flex min-h-6 items-center text-ink underline">
                              import
                            </Link>
                          ) : e.entityType === "payment" || e.entityType === "wallet" ? (
                            <Link href={`/admin/${e.entityType}s/${e.entityId}`} className="inline-flex min-h-6 items-center text-ink underline">
                              {e.entityType}
                            </Link>
                          ) : (
                            e.entityType
                          )}
                          <button type="button" className="flex min-h-6 items-center font-mono text-xs text-muted underline" title="Show only entries about this" onClick={() => filterBy({ entityType: e.entityType, entityId: e.entityId })}>
                            {e.entityId.slice(0, 8)}
                            <span className="sr-only">: show only entries about this</span>
                          </button>
                        </td>
                        <td className={`${TD} text-end ${expanded ? "border-b-0" : ""}`}>
                          <button
                            type="button"
                            className="btn-secondary btn-sm"
                            aria-expanded={expanded}
                            aria-controls={`audit-${e.id}`}
                            onClick={() =>
                              setOpen((s) => {
                                const next = new Set(s);
                                if (next.has(e.id)) next.delete(e.id);
                                else next.add(e.id);
                                return next;
                              })
                            }
                          >
                            {expanded ? "Hide" : "Changes"}
                          </button>
                        </td>
                      </tr>
                      {expanded ? (
                        <tr id={`audit-${e.id}`}>
                          <td colSpan={6} className={`${TD} bg-ground/60`}>
                            <Changes entry={e} />
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  );
                })}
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
    </>
  );
}
