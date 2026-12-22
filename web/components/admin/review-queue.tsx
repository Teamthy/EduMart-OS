"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { unwrap } from "@/lib/api/client";
import { formatDateTime } from "@/lib/admin/format";
import type { AdminQuestionSummary } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH } from "./ui";

type List = { status: "loading" | "ready" | "error"; items: AdminQuestionSummary[]; nextCursor?: string; message?: string; loadingMore?: boolean };

/** The questions waiting for a reviewer, in the order the API lists them. */
export function ReviewQueue() {
  const [list, setList] = useState<List>({ status: "loading", items: [] });

  const load = useCallback(async (cursor?: string) => {
    if (cursor) setList((l) => ({ ...l, loadingMore: true }));
    try {
      const page = await unwrap(api.GET("/v1/admin/questions", { params: { query: { status: "in_review", limit: 50, ...(cursor ? { cursor } : {}) } } }));
      setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
    } catch (err) {
      setList((l) => (cursor ? { ...l, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <>
      <PageTitle
        title="Review queue"
        action={
          list.items[0] ? (
            <Link href={`/admin/review/${list.items[0].id}`} className="btn-primary btn-sm">
              Start reviewing
            </Link>
          ) : undefined
        }
      >
        Questions waiting to be published or sent back, most recently changed first.
      </PageTitle>
      {list.status === "loading" ? <Loading /> : null}
      {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {list.status === "ready" && list.items.length === 0 ? (
        <p className="card mt-4 text-sm text-muted" data-testid="queue-empty">
          Nothing is waiting for review.
        </p>
      ) : null}
      {list.status === "ready" && list.items.length > 0 ? (
        <>
          <TableBox label="Questions waiting for review">
            <table className="w-full min-w-[38rem] border-collapse" data-testid="queue">
              <thead>
                <tr>
                  <th scope="col" className={TH}>Question</th>
                  <th scope="col" className={TH}>Subject and topic</th>
                  <th scope="col" className={TH}>Written by</th>
                  <th scope="col" className={TH}>Changed</th>
                </tr>
              </thead>
              <tbody>
                {list.items.map((q) => (
                  <tr key={q.id}>
                    <th scope="row" className={`${TD} max-w-[28rem] text-start font-medium`}>
                      <Link href={`/admin/review/${q.id}`} className="line-clamp-2 break-words text-ink underline" dir="auto">
                        {q.stemExcerpt}
                      </Link>
                    </th>
                    <td className={TD}>
                      <span className="font-semibold">{q.subjectName}</span>
                      <span className="block text-xs text-muted">{q.topicName ?? "No topic yet"}</span>
                    </td>
                    <td className={`${TD} whitespace-nowrap`}>{q.createdByName ?? "—"}</td>
                    <td className={`${TD} whitespace-nowrap text-muted`}>{formatDateTime(q.updatedAt)}</td>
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
    </>
  );
}
