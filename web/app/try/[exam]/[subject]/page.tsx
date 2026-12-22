"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { accessToken } from "@/lib/auth";
import { guestToken, saveGuestToken } from "@/lib/guest";
import { api } from "@/lib/session";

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
        const used = err instanceof ApiError && (err.code === "forbidden" || err.code === "unauthenticated");
        setError({ message: err instanceof Error ? err.message : "Something went wrong.", used });
      }
    })();
  }, [exam, subject, router]);

  if (!error) {
    return (
      <p className="page py-10 text-muted" role="status">
        Preparing your free practice set…
      </p>
    );
  }
  return (
    <main id="main" className="page py-10" role="alert">
      <h1 className="text-2xl font-extrabold">{error.used ? "You have used your free set" : "We could not start your practice"}</h1>
      <p className="mt-2">{error.message}</p>
      <Link href={error.used ? "/sign-up" : `/exams/${exam}/${subject}`} className="btn-primary mt-5">
        {error.used ? "Create a free account" : "Go back"}
      </Link>
    </main>
  );
}
