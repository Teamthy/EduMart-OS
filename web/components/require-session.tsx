"use client";

import { usePathname, useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { useSession } from "@/lib/session";

/**
 * Shows its children only to a signed-in student who has finished setting up. This is a
 * convenience for navigation, not a security control: the API refuses every request that
 * lacks a valid token, whatever the browser shows.
 */
export function RequireSession({ children, allowIncomplete = false }: { children: ReactNode; allowIncomplete?: boolean }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();

  const needsSignIn = session.status === "signed-out";
  const needsSetup = session.status === "ready" && !session.profile.onboarded && !allowIncomplete;
  const alreadySetUp = session.status === "ready" && session.profile.onboarded && pathname === "/welcome";

  useEffect(() => {
    if (needsSignIn) router.replace("/sign-in");
    else if (needsSetup) router.replace("/welcome");
    else if (alreadySetUp) router.replace("/home");
  }, [needsSignIn, needsSetup, alreadySetUp, router]);

  if (session.status === "error") {
    return (
      <div className="page py-10" role="alert">
        <p className="font-semibold">{session.message}</p>
        <button type="button" className="btn-primary mt-4" onClick={() => void session.reload()}>
          Try again
        </button>
      </div>
    );
  }
  if (session.status !== "ready" || needsSetup || alreadySetUp) {
    return (
      <div className="page flex items-center gap-3 py-10" role="status" aria-live="polite">
        <span aria-hidden className="spinner" />
        <p className="text-muted">Loading…</p>
      </div>
    );
  }
  return <>{children}</>;
}
