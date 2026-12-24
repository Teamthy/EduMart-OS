"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/icons";
import { RichText } from "@/components/rich-text";
import { ApiError, unwrap, type QuestionReport } from "@/lib/api/client";
import { formatDate } from "@/lib/admin/format";
import { reasonLabel, REPORT_STATUS_NAMES, REPORT_STATUS_TONE, tidyExcerpt } from "@/lib/reports";
import { api, useSession } from "@/lib/session";

type State = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; reports: QuestionReport[] };

/** The problems this student has reported, newest first, each with the reviewer's answer. */
export default function MyReportsPage() {
  const session = useSession();
  const ready = session.status === "ready";
  const [state, setState] = useState<State>({ status: "loading" });

  const load = useCallback(async () => {
    setState({ status: "loading" });
    try {
      const res = await unwrap(api.GET("/v1/me/reports"));
      setState({ status: "ready", reports: res.data });
    } catch (err) {
      setState({ status: "error", message: err instanceof ApiError ? err.message : "Could not load your reports. Check your connection." });
    }
  }, []);
  useEffect(() => {
    if (ready) void load();
  }, [ready, load]);

  return (
    <div className="flex flex-col gap-3.5 lg:max-w-2xl">
      <header>
        <Link href="/profile" className="inline-flex min-h-11 items-center gap-1 text-13 font-semibold text-muted">
          <Icon name="back" size={16} />
          Profile
        </Link>
        <h1 className="font-display text-22 leading-tight font-bold lg:text-3xl">Your reports</h1>
        <p className="mt-1 text-sm text-muted">Problems you reported with questions, and what our reviewers said.</p>
      </header>

      {state.status === "loading" ? (
        <p className="flex items-center gap-3 text-muted" role="status">
          <span aria-hidden className="spinner" />
          Loading…
        </p>
      ) : null}
      {state.status === "error" ? (
        <div role="alert" className="alert-error flex flex-wrap items-center justify-between gap-3">
          <span>{state.message}</span>
          <button type="button" className="btn-secondary btn-sm" onClick={() => void load()}>
            Try again
          </button>
        </div>
      ) : null}
      {state.status === "ready" && state.reports.length === 0 ? (
        <p className="card text-sm text-muted" data-testid="reports-empty">
          You have not reported anything. If a question or its answer looks wrong, tap “Report a problem” under its explanation.
        </p>
      ) : null}
      {state.status === "ready" && state.reports.length > 0 ? (
        <ul className="flex flex-col gap-2.5" data-testid="my-reports">
          {state.reports.map((r) => (
            <li key={r.id} className="card flex flex-col gap-2" data-status={r.status}>
              <div className="flex flex-wrap items-center gap-2">
                <span className={`rounded-full px-2.5 py-1 text-xs font-bold ${REPORT_STATUS_TONE[r.status]}`}>{REPORT_STATUS_NAMES[r.status]}</span>
                <span className="text-xs text-muted">
                  {r.subjectName} · {formatDate(r.createdAt)}
                </span>
              </div>
              <RichText source={tidyExcerpt(r.questionExcerpt)} lang={r.questionLang} dir={r.questionDir} className="text-sm break-words" />
              <p className="text-13 text-muted">
                <span className="font-semibold text-ink">You said:</span> {reasonLabel(r.reason)}
                {r.note ? ` — ${r.note}` : ""}
              </p>
              {r.resolution ? (
                <p className="rounded-field bg-ground p-3 text-sm" data-testid="report-answer">
                  <span className="block text-xs font-bold text-muted">Reviewer’s answer</span>
                  {r.resolution}
                </p>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
