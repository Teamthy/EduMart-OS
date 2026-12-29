"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { PracticePlayer } from "@/components/practice-player";
import { ApiError, unwrap, type PracticeSet } from "@/lib/api/client";
import { accessToken } from "@/lib/auth";
import { api } from "@/lib/session";

type State = { status: "loading" } | { status: "error"; message: string; mockRunning: boolean } | { status: "ready"; set: PracticeSet; signedIn: boolean };

// The practice screen fills the display with no tab bar, for students and trial guests alike.
export default function PracticeSetPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [state, setState] = useState<State>({ status: "loading" });

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const signedIn = (await accessToken()) !== null;
        const set = await unwrap(api.GET("/v1/practice-sets/{setId}", { params: { path: { setId: id } } }));
        if (!cancelled) setState({ status: "ready", set, signedIn });
      } catch (err) {
        if (cancelled) return;
        if (err instanceof ApiError && err.code === "unauthenticated") {
          router.replace("/sign-in");
          return;
        }
        setState({ status: "error", message: err instanceof Error ? err.message : "Something went wrong.", mockRunning: err instanceof ApiError && err.code === "mock_running" });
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
        Loading your questions…
      </p>
    );
  }
  if (state.status === "error") {
    return (
      <main id="main" className="mx-auto w-full max-w-md px-5 py-10">
        <p role="alert" className="text-15 font-semibold">{state.message}</p>
        <Link href={state.mockRunning ? "/mocks" : "/"} className="btn-primary mt-4">
          {state.mockRunning ? "Go to your mock exams" : "Go to the home page"}
        </Link>
      </main>
    );
  }
  return <PracticePlayer initial={state.set} signedIn={state.signedIn} />;
}
