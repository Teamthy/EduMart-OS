"use client";

import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import type { MockExam } from "@/lib/api/client";
import { answersKey, flagsKey, removeKey } from "@/lib/mock/queue";
import { MockRunner } from "./mock-runner";

// The result screen is not needed while the clock is running, so it stays out of the exam's
// first download. It is fetched as soon as the exam is on screen, well before it is wanted,
// and a failed fetch is tried again: the end of an exam is the worst moment to lose it.
async function loadResult(tries = 4): Promise<typeof import("./mock-result")> {
  try {
    return await import("./mock-result");
  } catch (err) {
    if (tries <= 1) throw err;
    await new Promise((resolve) => setTimeout(resolve, 1500));
    return loadResult(tries - 1);
  }
}
const MockResult = lazy(async () => ({ default: (await loadResult()).MockResult }));

/** A mock exam: the running paper while the clock is going, the result once it is scored. */
export function MockExamScreen({ initial, initialOffset }: { initial: MockExam; initialOffset: number }) {
  const [exam, setExam] = useState(initial);
  const over = exam.status !== "in_progress";

  // Once the exam is scored, the answers and flags kept on this device have done their job.
  useEffect(() => {
    if (!over) return;
    try {
      removeKey(window.localStorage, answersKey(exam.id));
      removeKey(window.localStorage, flagsKey(exam.id));
    } catch {
      // No storage, nothing to clear.
    }
  }, [over, exam.id]);

  useEffect(() => {
    void loadResult().catch(() => undefined);
  }, []);

  const onFinished = useCallback((result: MockExam) => {
    setExam(result);
    window.scrollTo({ top: 0 });
  }, []);

  if (!over) return <MockRunner exam={exam} initialOffset={initialOffset} onFinished={onFinished} />;
  return (
    <Suspense
      fallback={
        <p className="page flex items-center gap-3 py-10 text-muted" role="status">
          <span aria-hidden className="spinner" />
          Loading your result…
        </p>
      }
    >
      <MockResult exam={exam} />
    </Suspense>
  );
}
