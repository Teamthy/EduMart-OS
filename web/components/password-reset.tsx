"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { hasSession, requestPasswordReset, setNewPassword } from "@/lib/auth";

const backToSignIn = (
  <p className="mt-4 text-center text-sm text-muted">
    <Link href="/sign-in" className="inline-flex min-h-11 items-center font-semibold text-violet">
      Back to sign in
    </Link>
  </p>
);

/** Asks for the account's email and sends the link for choosing a new password. */
export function ForgotPasswordForm() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sentTo, setSentTo] = useState<string | null>(null);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = String(new FormData(event.currentTarget).get("email") ?? "").trim();
    setError(null);
    setBusy(true);
    const result = await requestPasswordReset(email);
    setBusy(false);
    if (!result.ok) setError(result.message);
    else setSentTo(email);
  }

  if (sentTo) {
    return (
      <div>
        <div role="status" className="alert-info flex flex-col gap-1.5" data-testid="reset-sent">
          <p>
            If <span className="break-all">{sentTo}</span> has an Edumart account, we have sent it a link for choosing a new password.
          </p>
          <p className="font-normal">Open the link on this phone or computer, in this same browser. It can take a minute to arrive; check your spam folder too.</p>
        </div>
        <button type="button" className="btn-secondary mt-3.5 w-full" onClick={() => setSentTo(null)}>
          Use a different email
        </button>
        {backToSignIn}
      </div>
    );
  }

  return (
    <div>
      <p className="mb-4 text-sm text-muted">Enter the email address you signed up with and we will send you a link for choosing a new one.</p>
      <form onSubmit={onSubmit} className="space-y-3.5">
        <div>
          <label htmlFor="email" className="label">
            Email address
          </label>
          <input id="email" name="email" type="email" className="field" autoComplete="email" inputMode="email" required />
        </div>
        {error ? (
          <p role="alert" className="alert-error">
            {error}
          </p>
        ) : null}
        <button type="submit" className="btn-primary w-full" disabled={busy}>
          {busy ? "Please wait…" : "Send the link"}
        </button>
      </form>
      {backToSignIn}
    </div>
  );
}

/**
 * Where the link in the email lands. The link signs this browser in; without that (an old
 * link, one already used, or one opened in another browser) there is nothing to change.
 */
export function NewPasswordForm() {
  const router = useRouter();
  const [state, setState] = useState<"checking" | "ready" | "no-link">("checking");
  const [show, setShow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    void hasSession().then((ok) => {
      if (!cancelled) setState(ok ? "ready" : "no-link");
    });
    return () => {
      cancelled = true;
    };
  }, []);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const password = String(new FormData(event.currentTarget).get("password") ?? "");
    setError(null);
    if (password.length < 8) {
      setError("Choose a password of at least 8 characters.");
      return;
    }
    setBusy(true);
    const result = await setNewPassword(password);
    if (!result.ok) {
      setBusy(false);
      setError(result.message);
      return;
    }
    router.replace("/home");
  }

  if (state === "checking") {
    return (
      <p className="flex items-center gap-3 text-muted" role="status">
        <span aria-hidden className="spinner" />
        Checking your link…
      </p>
    );
  }
  if (state === "no-link") {
    return (
      <div data-testid="reset-expired">
        <p role="alert" className="alert-error">
          This link has expired, was already used, or was opened in a different browser from the one you asked in.
        </p>
        <Link href="/forgot-password" className="btn-primary mt-3.5 w-full">
          Send a new link
        </Link>
        {backToSignIn}
      </div>
    );
  }

  return (
    <form onSubmit={onSubmit} className="space-y-3.5" noValidate>
      <div>
        <label htmlFor="password" className="label">
          New password
        </label>
        <div className="relative">
          <input
            id="password"
            name="password"
            type={show ? "text" : "password"}
            className="field pe-18"
            autoComplete="new-password"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            required
            minLength={8}
            aria-describedby="password-hint"
          />
          <button
            type="button"
            aria-pressed={show}
            aria-controls="password"
            onClick={() => setShow((v) => !v)}
            className="absolute inset-y-0 end-0 flex min-w-16 items-center justify-center rounded-e-field px-3 text-13 font-semibold text-violet"
          >
            {show ? "Hide" : "Show"}
            <span className="sr-only"> password</span>
          </button>
        </div>
        <p id="password-hint" className="mt-1.5 text-xs text-muted">
          At least 8 characters.
        </p>
      </div>
      {error ? (
        <p role="alert" className="alert-error">
          {error}
        </p>
      ) : null}
      <button type="submit" className="btn-primary w-full" disabled={busy}>
        {busy ? "Please wait…" : "Save and continue"}
      </button>
    </form>
  );
}
