"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { resendConfirmation, signIn, signInWithGoogle, signUp } from "@/lib/auth";
import { publicConfig } from "@/lib/config";
import { nextPath } from "@/lib/next-path";

export function AuthForm({ mode }: { mode: "sign-in" | "sign-up" }) {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  // Set when sign-in is refused because the address was never confirmed: offer the email again.
  const [unconfirmed, setUnconfirmed] = useState<string | null>(null);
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
      setUnconfirmed(result.message.startsWith("Confirm your email") ? email : null);
      return;
    }
    setUnconfirmed(null);
    if (!result.session) {
      setNotice("Check your email and tap the link we sent to finish creating your account.");
      return;
    }
    router.replace(nextPath(window.location.search, window.location.origin));
  }

  async function onResend() {
    if (!unconfirmed) return;
    setBusy(true);
    const result = await resendConfirmation(unconfirmed);
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    setError(null);
    setUnconfirmed(null);
    setNotice("We sent the email again. Check your inbox, and your spam folder.");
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
          <div className="relative">
            <input
              id="password"
              name="password"
              type={showPassword ? "text" : "password"}
              className="field pe-18"
              autoComplete={isSignUp ? "new-password" : "current-password"}
              autoCapitalize="none"
              autoCorrect="off"
              spellCheck={false}
              required
              minLength={isSignUp ? 8 : undefined}
              aria-describedby={isSignUp ? "password-hint" : undefined}
            />
            {/* The name comes from the button's own text, so "Password" still names only the field. */}
            <button
              type="button"
              aria-pressed={showPassword}
              aria-controls="password"
              onClick={() => setShowPassword((v) => !v)}
              className="absolute inset-y-0 end-0 flex min-w-16 items-center justify-center rounded-e-field px-3 text-13 font-semibold text-violet"
            >
              {showPassword ? "Hide" : "Show"}
              <span className="sr-only"> password</span>
            </button>
          </div>
          {isSignUp ? (
            <p id="password-hint" className="mt-1.5 text-xs text-muted">
              At least 8 characters.
            </p>
          ) : null}
        </div>
        {!isSignUp ? (
          <p className="-mt-1.5 text-end">
            <Link href="/forgot-password" className="inline-flex min-h-11 items-center text-13 font-semibold text-violet">
              Forgot your password?
            </Link>
          </p>
        ) : null}
        {error ? (
          <p role="alert" className="alert-error">
            {error}
          </p>
        ) : null}
        {unconfirmed ? (
          <button type="button" className="btn-secondary w-full" disabled={busy} onClick={() => void onResend()}>
            Send the email again
          </button>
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
