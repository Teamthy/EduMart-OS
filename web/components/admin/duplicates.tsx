"use client";

import Link from "next/link";
import { similarityPercent } from "@/lib/admin/format";
import type { QuestionDuplicate } from "@/lib/admin/types";
import { StatusPill, type Loadable } from "./ui";

export function DuplicateList({ items }: { items: QuestionDuplicate[] }) {
  return (
    <ul className="mt-2 grid gap-2" data-testid="duplicates">
      {items.map((d) => (
        <li key={d.id} className="rounded-field border border-line p-3 text-sm">
          <span className="flex flex-wrap items-center gap-2">
            <span className="tag">{similarityPercent(d.similarity)} similar</span>
            <StatusPill status={d.status} />
          </span>
          <Link href={`/admin/questions/${d.id}`} target="_blank" rel="noopener" className="mt-1.5 block break-words text-ink underline" dir="auto">
            {d.stemExcerpt}
            <span className="sr-only"> (opens in a new tab)</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** Other questions in the same subject whose text is the same or close, as the API finds them. */
export function DuplicatesPanel({ state, saved }: { state: Loadable<QuestionDuplicate[]>; saved: boolean }) {
  return (
    <section className="card" aria-labelledby="duplicates-heading">
      <h2 id="duplicates-heading" className="title-section">
        Likely duplicates
      </h2>
      {!saved ? (
        <p className="mt-1 text-sm text-muted">Save the draft and the bank is searched for questions with the same or very similar text.</p>
      ) : state.status === "loading" ? (
        <p className="mt-1 text-sm text-muted" role="status">
          Checking the bank…
        </p>
      ) : state.status === "error" ? (
        <p className="mt-1 text-sm font-semibold text-wrong" role="alert">
          {state.message}
        </p>
      ) : state.data.length === 0 ? (
        <p className="mt-1 text-sm text-muted" data-testid="no-duplicates">
          None found in this subject.
        </p>
      ) : (
        <>
          <p className="mt-1 text-sm text-muted">Compared with the text as last saved. Check these before sending the question on.</p>
          <DuplicateList items={state.data} />
        </>
      )}
    </section>
  );
}
