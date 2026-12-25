"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { accessToken } from "@/lib/auth";
import { guestToken, saveGuestToken } from "@/lib/guest";
import { api } from "@/lib/session";
import { askFromRefusal } from "@/lib/wallet/cost";

// Starts the free trial: one practice set with no account. A signed-in student who lands
// here simply gets a normal set.
export default function TryPage() {
  const { exam, subject } = useParams<{ exam: string; subject: string }>();
  const router = useRouter();
  const [error, setError] = useState<{ message: string; used: boolean } | null>(null);
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    (async () => {
      try {
        if (!(await accessToken()) && !guestToken()) {
          const session = await unwrap(api.POST("/v1/guest-sessions"));
          saveGuestToken(session.token);
        }
        const set = await unwrap(api.POST("/v1/practice-sets", { body: { examCode: exam, subjectSlug: subject, count: 10 } }));
        router.replace(`/practice/${set.id}`);
      } catch (err) {
        // A signed-in student out of free questions: the builder is where the price is asked about.
        if (askFromRefusal(err, "practice")) {
          router.replace(`/practice?subject=${encodeURIComponent(subject)}`);
          return;
        }
        const used = err instanceof ApiError && (err.code === "forbidden" || err.code === "unauthenticated");
        setError({ message: err instanceof Error ? err.message : "Something went wrong.", used });
      }
    })();
  }, [exam, subject, router]);

  if (!error) {
    return (
      <p className="page flex items-center gap-3 py-10 text-muted" role="status">
        <span aria-hidden className="spinner" />
        Preparing your free practice set…
      </p>
    );
  }
  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-md flex-col px-5 pb-5" role="alert">
      <div className="flex flex-1 flex-col justify-center gap-4 py-10">
        {error.used ? (
          <div className="flex flex-col gap-2 rounded-hero bg-orange p-4.5">
            <h1 className="font-display text-26 leading-tight font-bold">You have used your free set</h1>
            <p className="text-sm text-ink-soft">{error.message}</p>
          </div>
        ) : (
          <>
            <h1 className="title-page">We could not start your practice</h1>
            <p className="text-15 text-muted">{error.message}</p>
          </>
        )}
      </div>
      <Link href={error.used ? "/sign-up" : `/exams/${exam}/${subject}`} className="btn-primary">
        {error.used ? "Create a free account" : "Go back"}
      </Link>
    </main>
  );
}
