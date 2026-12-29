"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { Icon } from "@/components/icons";
import { ApiError } from "@/lib/api/client";
import { formatPoints } from "@/lib/format";
import { api, useSession } from "@/lib/session";

const WORD = "DELETE";

/** Deleting the account: what goes, what it costs, and a word to type so it is never a slip. */
export default function DeleteAccountPage() {
  const session = useSession();
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const points = session.status === "ready" ? (session.profile.wallet?.balance ?? 0) : 0;
  const confirmed = typed.trim().toUpperCase() === WORD;

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!confirmed) {
      setError(`Type ${WORD} to confirm.`);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const { error: refused, response } = await api.POST("/v1/me/deletion", { body: { pointsLost: points } });
      if (refused) {
        // The points shown are out of date: load the new number, so what is confirmed is true.
        if (response.status === 409) await session.reload();
        throw new ApiError(response.status, refused);
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "You appear to be offline. Nothing was deleted.");
      setBusy(false);
      return;
    }
    setDone(true);
    // Clears everything Edumart kept on this phone, downloads included.
    await session.signOut().catch(() => undefined);
  }

  return (
    <main id="main" className="mx-auto flex w-full max-w-md flex-col gap-3.5 px-5 pt-4 pb-10">
      {done ? (
        <div role="status" className="flex flex-col gap-3.5 pt-6">
          <h1 className="font-display text-22 leading-tight font-bold">Your account has been deleted</h1>
          <p>Your details, answers and points are gone, and nothing is left on this phone. Good luck with your exams.</p>
          <Link href="/" className="btn-primary">
            Go to the start page
          </Link>
        </div>
      ) : session.status === "ready" ? (
        <>
          <header>
            <Link href="/profile" className="inline-flex min-h-11 items-center gap-1 text-13 font-semibold text-muted">
              <Icon name="back" size={16} />
              Profile
            </Link>
            <h1 className="font-display text-22 leading-tight font-bold">Delete your account</h1>
          </header>
          <p>This happens at once and cannot be undone. You will lose:</p>
          <ul className="flex flex-col gap-2 rounded-row bg-white p-4 text-sm">
            <li>Your name, email address and settings</li>
            <li>Every answer, score, mock exam and saved question</li>
            <li>Sets you downloaded for offline practice</li>
            <li className="font-bold" data-testid="points-lost">
              {points > 0 ? `${formatPoints(points)}, which will not be paid back` : "You have no points to lose"}
            </li>
          </ul>
          <p className="text-13 text-muted">
            Records of payments stay for our accounts, with no link to you.{" "}
            <Link href="/privacy" className="text-ink underline">
              Read the privacy policy
            </Link>
          </p>
          <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-3.5" noValidate>
            <div>
              <label htmlFor="confirm" className="label">
                Type {WORD} to confirm
              </label>
              <input
                id="confirm"
                className="field"
                autoComplete="off"
                autoCapitalize="characters"
                spellCheck={false}
                value={typed}
                aria-invalid={error !== null && !confirmed}
                aria-describedby={error ? "delete-error" : undefined}
                onChange={(e) => setTyped(e.target.value)}
              />
            </div>
            {error ? (
              <p id="delete-error" role="alert" className="alert-error">
                {error}
              </p>
            ) : null}
            <button type="submit" className="btn-primary" disabled={busy}>
              {busy ? "Deleting…" : "Delete my account"}
            </button>
            <Link href="/profile" className="btn-ghost w-full">
              Keep my account
            </Link>
          </form>
        </>
      ) : session.status === "loading" ? (
        <p role="status" className="flex items-center gap-3 py-10 text-muted">
          <span aria-hidden className="spinner" />
          Loading…
        </p>
      ) : (
        <>
          <h1 className="font-display text-22 leading-tight font-bold">Delete your account</h1>
          <p role="alert">{session.status === "error" ? session.message : "Sign in first, so we know which account to delete."}</p>
          {session.status === "error" ? (
            <button type="button" className="btn-primary" onClick={() => void session.reload()}>
              Try again
            </button>
          ) : (
            <Link href="/sign-in" className="btn-primary">
              Sign in
            </Link>
          )}
        </>
      )}
    </main>
  );
}
