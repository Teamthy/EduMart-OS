"use client";

import { useCallback, useEffect, useState } from "react";
import { unwrap, type WalletEntry } from "@/lib/api/client";
import { formatPoints } from "@/lib/format";
import { api } from "@/lib/session";
import { entryTitle, signed, type KnownMocks } from "@/lib/wallet/entries";

type List = { status: "loading" | "ready" | "error"; items: WalletEntry[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const when = new Intl.DateTimeFormat("en-NG", { day: "numeric", month: "short", year: "numeric", hour: "numeric", minute: "2-digit" });

/** Every change to the student's points, newest first. */
export function History() {
  const [list, setList] = useState<List>({ status: "loading", items: [] });
  const [mocks, setMocks] = useState<KnownMocks | null>(null);

  const load = useCallback(async (cursor?: string) => {
    if (cursor) setList((l) => ({ ...l, loadingMore: true, message: undefined }));
    else setList({ status: "loading", items: [] });
    try {
      const page = await unwrap(api.GET("/v1/me/wallet/entries", { params: { query: cursor ? { cursor } : {} } }));
      setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
    } catch (err) {
      const message = err instanceof Error ? err.message : "Something went wrong.";
      setList((l) => (cursor ? { ...l, loadingMore: false, message } : { status: "error", items: [], message }));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  // Only a student who has spent points needs the list that tells mock exams from practice sets.
  const spent = list.items.some((e) => e.kind === "spend");
  useEffect(() => {
    if (!spent) return;
    void unwrap(api.GET("/v1/mock-exams", { params: { query: { limit: 50 } } })).then(
      (page) => setMocks({ items: page.data, complete: !page.nextCursor }),
      () => undefined,
    );
  }, [spent]);

  return (
    <section aria-labelledby="history-heading">
      <h2 id="history-heading" className="title-section">
        History
      </h2>
      {list.status === "loading" ? (
        <p className="mt-2.5 flex items-center gap-3 text-muted" role="status">
          <span aria-hidden className="spinner" />
          Loading…
        </p>
      ) : null}
      {list.status === "ready" && list.items.length === 0 ? (
        <p className="card mt-2.5 text-sm text-muted" data-testid="history-empty">
          Nothing yet. Top-ups and the points you use are listed here.
        </p>
      ) : null}
      {list.items.length > 0 ? (
        <ul className="mt-2.5 rounded-row bg-white px-4" data-testid="history">
          {list.items.map((e) => (
            <li key={e.id} className="flex min-h-14 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0" data-kind={e.kind}>
              <span className="min-w-0">
                <span className="block text-15 font-semibold">{entryTitle(e, mocks)}</span>
                <span className="block text-xs text-muted">{when.format(new Date(e.createdAt))}</span>
              </span>
              <span className="shrink-0 text-right">
                <span className={`block text-15 font-bold ${e.delta > 0 ? "text-correct" : "text-ink"}`}>
                  {signed(e.delta)}
                  <span className="sr-only"> points</span>
                </span>
                <span className="block text-xs text-muted">Balance {formatPoints(e.balanceAfter)}</span>
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      {list.message ? (
        <div role="alert" className="alert-error mt-2.5 flex flex-wrap items-center justify-between gap-3">
          <span>{list.message}</span>
          <button type="button" className="btn-secondary btn-sm min-h-12!" onClick={() => void load(list.nextCursor)}>
            Try again
          </button>
        </div>
      ) : null}
      {list.nextCursor && !list.message ? (
        <button type="button" className="btn-secondary mt-3 w-full" disabled={list.loadingMore} onClick={() => void load(list.nextCursor)}>
          {list.loadingMore ? "Loading…" : "Load more"}
        </button>
      ) : null}
    </section>
  );
}
