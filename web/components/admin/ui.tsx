"use client";

import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { STATUS_NAMES } from "@/lib/admin/format";
import type { QuestionStatus } from "@/lib/admin/types";

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Something went wrong.";
}

const STATUS_TONE: Record<QuestionStatus, string> = {
  draft: "bg-track text-ink",
  in_review: "bg-notice-tint text-notice",
  published: "bg-correct-tint text-correct",
  retired: "bg-wrong-tint text-wrong",
};

/** A question's status. The word carries the meaning; the colour only helps the eye. */
export function StatusPill({ status }: { status: QuestionStatus }) {
  return (
    <span data-testid="status" data-status={status} className={`inline-block rounded-full px-2.5 py-1 text-xs font-bold whitespace-nowrap ${STATUS_TONE[status]}`}>
      {STATUS_NAMES[status]}
    </span>
  );
}

export function Loading({ label = "Loading…" }: { label?: string }) {
  return (
    <p className="mt-5 flex items-center gap-3 text-muted" role="status">
      <span aria-hidden className="spinner" />
      {label}
    </p>
  );
}

export function ErrorNote({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="alert-error mt-4 flex flex-wrap items-center justify-between gap-3">
      <span>{message}</span>
      {onRetry ? (
        <button type="button" className="btn-secondary btn-sm" onClick={onRetry}>
          Try again
        </button>
      ) : null}
    </div>
  );
}

export function PageTitle({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <h1 className="title-page">{title}</h1>
        {children ? <p className="mt-1 max-w-2xl text-sm text-muted">{children}</p> : null}
      </div>
      {action}
    </header>
  );
}

/**
 * A table that scrolls sideways inside its own box, so the page itself never does. The box is
 * `relative` so that text hidden for screen readers inside the table (which is positioned
 * absolutely) scrolls with it instead of widening the page.
 */
export function TableBox({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="relative mt-4 overflow-x-auto rounded-row bg-white" role="region" aria-label={label} tabIndex={0}>
      {children}
    </div>
  );
}

export const TH = "border-b border-line px-3 py-2.5 text-start text-xs font-bold whitespace-nowrap text-muted";
export const TD = "border-b border-line px-3 py-2.5 align-top text-sm";

export type Loadable<T> = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: T };

/** Loads something when `key` changes; `reload` loads it again without clearing what is shown. */
export function useLoad<T>(key: string | null, load: () => Promise<T>): { state: Loadable<T>; reload: () => Promise<void>; set: (data: T) => void } {
  const [state, setState] = useState<Loadable<T>>({ status: "loading" });
  const latest = useRef(load);
  latest.current = load;
  // Each load takes a number; only the newest one may write its result.
  const newest = useRef(0);

  const reload = useCallback(async () => {
    const mine = ++newest.current;
    try {
      const data = await latest.current();
      if (mine === newest.current) setState({ status: "ready", data });
    } catch (err) {
      if (mine === newest.current) setState({ status: "error", message: errorMessage(err) });
    }
  }, []);

  useEffect(() => {
    if (key === null) return;
    setState({ status: "loading" });
    void reload();
  }, [key, reload]);

  const set = useCallback((data: T) => setState({ status: "ready", data }), []);
  return { state, reload, set };
}
