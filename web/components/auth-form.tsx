"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { signIn, signInWithGoogle, signUp } from "@/lib/auth";
import { publicConfig } from "@/lib/config";
import { nextPath } from "@/lib/next-path";

export function AuthForm({ mode }: { mode: "sign-in" | "sign-up" }) {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const isSignUp = mode === "sign-up";

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const email = String(form.get("email") ?? "").trim();
    const password = String(form.get("password") ?? "");
    const firstName = String(form.get("firstName") ?? "").trim();
    setError(null);
    setNotice(null);
    if (isSignUp && password.length < 8) {
      setError("Choose a password of at least 8 characters.");
      return;
    }
    setBusy(true);
    const result = isSignUp ? await signUp(email, password, firstName) : await signIn(email, password);
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    if (!result.session) {
      setNotice("Check your email and tap the link we sent to finish creating your account.");
      return;
    }
    router.replace(nextPath(window.location.search, window.location.origin));
  }

  async function onGoogle() {
    setError(null);
    const result = await signInWithGoogle(nextPath(window.location.search, window.location.origin));
    if (!result.ok) setError(result.message);
  }

  return (
    <div>
      <form onSubmit={onSubmit} className="space-y-3.5" noValidate={false}>
        {isSignUp ? (
          <div>
            <label htmlFor="firstName" className="label">
              First name
            </label>
            <input id="firstName" name="firstName" className="field" autoComplete="given-name" required maxLength={60} />
          </div>
        ) : null}
        <div>
          <label htmlFor="email" className="label">
            Email address
          </label>
          <input id="email" name="email" type="email" className="field" autoComplete="email" inputMode="email" required />
        </div>
        <div>
          <label htmlFor="password" className="label">
            Password
          </label>
          <input
            id="password"
            name="password"
            type="password"
            className="field"
            autoComplete={isSignUp ? "new-password" : "current-password"}
            required
            minLength={isSignUp ? 8 : undefined}
            aria-describedby={isSignUp ? "password-hint" : undefined}
          />
          {isSignUp ? (
            <p id="password-hint" className="mt-1.5 text-xs text-muted">
              At least 8 characters.
            </p>
          ) : null}
        </div>
        {error ? (
          <p role="alert" className="alert-error">
            {error}
          </p>
        ) : null}
        {notice ? (
          <p role="status" className="alert-info">
            {notice}
          </p>
        ) : null}
        <button type="submit" className="btn-primary w-full" disabled={busy}>
          {busy ? "Please wait…" : isSignUp ? "Create account" : "Sign in"}
        </button>
      </form>

      {publicConfig.googleSignIn ? (
        <>
          <div aria-hidden className="my-3.5 flex items-center gap-3 text-xs text-muted">
            <span className="h-px flex-1 bg-line" />
            or
            <span className="h-px flex-1 bg-line" />
          </div>
          <button type="button" onClick={onGoogle} className="btn-secondary w-full">
            Continue with Google
          </button>
        </>
      ) : null}

      <p className="mt-4 text-center text-sm text-muted">
        {isSignUp ? (
          <>
            Already have an account?{" "}
            <Link href="/sign-in" className="inline-flex min-h-11 items-center font-semibold text-violet">
              Sign in
            </Link>
          </>
        ) : (
          <>
            New to Edumart?{" "}
            <Link href="/sign-up" className="inline-flex min-h-11 items-center font-semibold text-violet">
              Create an account
            </Link>
          </>
        )}
      </p>
      {isSignUp ? (
        <p className="mt-1 text-center text-xs leading-normal text-muted">
          By creating an account you agree to our{" "}
          <Link href="/terms" className="font-semibold text-violet underline">
            terms
          </Link>{" "}
          and{" "}
          <Link href="/privacy" className="font-semibold text-violet underline">
            privacy policy
          </Link>
          . If you are under 18, ask a parent or guardian first.
        </p>
      ) : null}
    </div>
  );
}
