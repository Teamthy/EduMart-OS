"use client";

import { useEffect, useState } from "react";
import { unwrap, type Exam, type ExamSubject } from "@/lib/api/client";
import { api } from "@/lib/session";

type Loadable<T> = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: T };

function useLoad<T>(key: string | null, load: () => Promise<T>): Loadable<T> {
  const [state, setState] = useState<Loadable<T>>({ status: "loading" });
  useEffect(() => {
    if (key === null) return;
    let cancelled = false;
    setState({ status: "loading" });
    load().then(
      (data) => !cancelled && setState({ status: "ready", data }),
      (err: unknown) => !cancelled && setState({ status: "error", message: err instanceof Error ? err.message : "Something went wrong." }),
    );
    return () => {
      cancelled = true;
    };
    // `load` is recreated each render; the key identifies what is being loaded.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return state;
}

export function useExams(): Loadable<Exam[]> {
  return useLoad("exams", async () => (await unwrap(api.GET("/v1/exams"))).data);
}

export function useExamSubjects(examCode: string | undefined): Loadable<ExamSubject[]> {
  return useLoad(examCode ?? null, async () =>
    (await unwrap(api.GET("/v1/exams/{examCode}/subjects", { params: { path: { examCode: examCode! } } }))).data,
  );
}
