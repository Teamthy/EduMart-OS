"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, unwrap, type MockQuestion, type MockSaveResult } from "@/lib/api/client";
import { api } from "@/lib/session";
import { answersKey, backoffMs, choose, confirm, initQueue, nextBatch, parseStored, readKey, toStored, unsentCount, writeKey, type QueueState } from "./queue";

/** What the student is told about their answers. "saved" is shown only once the server has confirmed. */
export type SaveStatus = "saved" | "saving" | "offline" | "retrying";

/** A short pause after the last tap, so quick changes of mind travel in one request. */
const DEBOUNCE_MS = 400;

type Options = {
  examId: string;
  questions: readonly MockQuestion[];
  /** Every confirmed save carries the server's clock; the countdown re-syncs from it. */
  onSynced: (result: MockSaveResult, sentAt: number, receivedAt: number) => void;
  /** The server refused a save because the exam is over (409). */
  onEnded: () => void;
  onSignedOut: () => void;
};

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined;
  }
}

/**
 * Holds the answers of a running exam and gets them to the server. A choice shows at once, is
 * written to localStorage, and is sent a moment later; a failed send is tried again with
 * growing pauses, and at once when the connection returns.
 */
export function useAnswerSync({ examId, questions, onSynced, onEnded, onSignedOut }: Options) {
  const [state, setState] = useState<QueueState>(() => initQueue(questions, parseStored(readKey(storage(), answersKey(examId)))));
  const [status, setStatus] = useState<SaveStatus>(() => (unsentCount(state) > 0 ? "saving" : "saved"));
  const stateRef = useRef(state);
  const running = useRef<Promise<boolean> | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const attempt = useRef(0);
  const stopped = useRef(false);
  const handlers = useRef({ onSynced, onEnded, onSignedOut });
  useEffect(() => {
    handlers.current = { onSynced, onEnded, onSignedOut };
  });

  const apply = useCallback(
    (next: QueueState) => {
      stateRef.current = next;
      setState(next);
      writeKey(storage(), answersKey(examId), JSON.stringify(toStored(next)));
    },
    [examId],
  );

  /** Sends until nothing is unsent. Resolves true when the server has everything. */
  const flush = useCallback((): Promise<boolean> => {
    clearTimeout(timer.current);
    if (running.current) return running.current;
    const run = async (): Promise<boolean> => {
      for (;;) {
        if (stopped.current) return false;
        const batch = nextBatch(stateRef.current);
        if (batch.length === 0) {
          attempt.current = 0;
          setStatus("saved");
          return true;
        }
        setStatus((s) => (s === "saved" ? "saving" : s));
        const sentAt = Date.now();
        try {
          const result = await unwrap(api.PUT("/v1/mock-exams/{mockId}/answers", { params: { path: { mockId: examId } }, body: { answers: batch } }));
          apply(confirm(stateRef.current, batch));
          attempt.current = 0;
          setStatus("saving");
          handlers.current.onSynced(result, sentAt, Date.now());
        } catch (err) {
          if (stopped.current) return false;
          const failure = err instanceof ApiError ? err : undefined;
          if (failure?.status === 409) {
            // Time ran out, or the exam was submitted elsewhere. Nothing more can be saved.
            stopped.current = true;
            handlers.current.onEnded();
            return false;
          }
          if (failure?.code === "unauthenticated") {
            handlers.current.onSignedOut();
            return false;
          }
          if (failure?.code === "validation_failed" || failure?.code === "bad_request") {
            // The server will never take this batch (it should not happen: the options come
            // from the exam itself). Trying for ever would also block submitting, so let go.
            apply(confirm(stateRef.current, batch));
            continue;
          }
          attempt.current += 1;
          setStatus(failure?.code === "network" || !navigator.onLine ? "offline" : "retrying");
          timer.current = setTimeout(() => void flush(), backoffMs(attempt.current));
          return false;
        }
      }
    };
    running.current = run().finally(() => {
      running.current = null;
    });
    return running.current;
  }, [apply, examId]);

  /** Chooses an option, or clears the answer with null. */
  const select = useCallback(
    (questionId: string, optionId: string | null, spentMs: number) => {
      if (stopped.current) return;
      const next = choose(stateRef.current, questionId, optionId, spentMs);
      if (next === stateRef.current) return;
      apply(next);
      setStatus((s) => (s === "saved" ? "saving" : s));
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void flush(), DEBOUNCE_MS);
    },
    [apply, flush],
  );

  useEffect(() => {
    stopped.current = false;
    // Answers kept from before a reload go out straight away.
    if (unsentCount(stateRef.current) > 0) void flush();
    const online = () => void flush();
    const offline = () => setStatus("offline");
    const hidden = () => {
      if (document.visibilityState === "hidden" && unsentCount(stateRef.current) > 0) void flush();
    };
    const leaving = (event: BeforeUnloadEvent) => {
      if (unsentCount(stateRef.current) > 0) event.preventDefault();
    };
    window.addEventListener("online", online);
    window.addEventListener("offline", offline);
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("beforeunload", leaving);
    return () => {
      stopped.current = true;
      clearTimeout(timer.current);
      window.removeEventListener("online", online);
      window.removeEventListener("offline", offline);
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("beforeunload", leaving);
    };
  }, [flush]);

  return { state, status, select, flush };
}
