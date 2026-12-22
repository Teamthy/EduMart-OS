"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { MockExamScreen } from "@/components/mock/mock-exam";
import { ApiError, unwrap, type MockExam } from "@/lib/api/client";
import { accessToken } from "@/lib/auth";
import { clockOffset } from "@/lib/mock/timer";
import { api } from "@/lib/session";

type State = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; exam: MockExam; offset: number };

// The exam fills the display with no tab bar, like practice. It is for signed-in students only.
export default function MockExamPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [state, setState] = useState<State>({ status: "loading" });

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        if ((await accessToken()) === null) {
          router.replace("/sign-in");
          return;
        }
        const sentAt = Date.now();
        const exam = await unwrap(api.GET("/v1/mock-exams/{mockId}", { params: { path: { mockId: id } } }));
        if (!cancelled) setState({ status: "ready", exam, offset: clockOffset(exam.serverTime, sentAt, Date.now()) });
      } catch (err) {
        if (cancelled) return;
        if (err instanceof ApiError && err.code === "unauthenticated") {
          router.replace("/sign-in");
          return;
        }
        setState({ status: "error", message: err instanceof Error ? err.message : "Something went wrong." });
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [id, router]);

  if (state.status === "loading") {
    return (
      <p className="page flex items-center gap-3 py-10 text-muted" role="status">
        <span aria-hidden className="spinner" />
        Loading your exam…
      </p>
    );
  }
  if (state.status === "error") {
    return (
      <main id="main" className="mx-auto w-full max-w-md px-5 py-10" role="alert">
        <p className="text-15 font-semibold">{state.message}</p>
        <Link href="/mocks" className="btn-primary mt-4">
          Back to mock exams
        </Link>
      </main>
    );
  }
  return <MockExamScreen initial={state.exam} initialOffset={state.offset} />;
}
