"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { RequireSession } from "@/components/require-session";
import { Logo } from "@/components/site-header";
import { ApiError } from "@/lib/api/client";
import { examYearOptions } from "@/lib/format";
import { SessionProvider, useSession } from "@/lib/session";
import { useExams } from "@/lib/use-catalogue";

export default function WelcomePage() {
  return (
    <SessionProvider>
      <RequireSession allowIncomplete>
        <div className="mx-auto w-full max-w-md px-4 py-4">
          <Logo />
          <main id="main" className="mt-4">
            <SetupForm />
          </main>
        </div>
      </RequireSession>
    </SessionProvider>
  );
}

function SetupForm() {
  const session = useSession();
  const router = useRouter();
  const exams = useExams();
  const [under18, setUnder18] = useState<boolean | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  if (session.status !== "ready") return null;

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const next: Record<string, string> = {};
    const firstName = String(form.get("firstName") ?? "").trim();
    const targetExam = String(form.get("targetExam") ?? "");
    if (!firstName) next.firstName = "Enter your first name.";
    if (!targetExam) next.targetExam = "Choose the exam you are preparing for.";
    if (under18 === null) next.isUnder18 = "Tell us whether you are under 18.";
    if (under18 && form.get("guardianConsent") !== "on") next.guardianConsent = "A parent or guardian must agree before you continue.";
    if (form.get("termsAccepted") !== "on") next.termsAccepted = "You need to accept the terms to use Edumart.";
    setErrors(next);
    setMessage(null);
    if (Object.keys(next).length > 0) return;

    setBusy(true);
    try {
      await session.update({
        firstName,
        targetExam,
        examYear: Number(form.get("examYear")),
        isUnder18: under18 ?? false,
        guardianConsent: under18 ? true : undefined,
        termsAccepted: true,
      });
      router.replace("/home");
    } catch (err) {
      if (err instanceof ApiError && Object.keys(err.fields).length > 0) setErrors(err.fields);
      else setMessage(err instanceof Error ? err.message : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  }

  const hint = (field: string) =>
    errors[field] ? (
      <p id={`${field}-error`} role="alert" className="mt-1 text-sm font-semibold text-danger">
        {errors[field]}
      </p>
    ) : null;

  return (
    <>
      <h1 className="text-2xl font-extrabold">Set up your account</h1>
      <p className="mt-1 text-muted">This takes less than a minute.</p>
      <form onSubmit={onSubmit} className="card mt-4 space-y-5" noValidate>
        <div>
          <label htmlFor="firstName" className="label">
            First name
          </label>
          <input id="firstName" name="firstName" className="field" defaultValue={session.profile.firstName} autoComplete="given-name" maxLength={60} aria-describedby={errors.firstName ? "firstName-error" : undefined} />
          {hint("firstName")}
        </div>

        <fieldset>
          <legend className="label">Which exam are you preparing for?</legend>
          {exams.status === "loading" ? <p className="text-muted">Loading exams…</p> : null}
          {exams.status === "error" ? <p role="alert" className="text-danger">{exams.message}</p> : null}
          {exams.status === "ready" ? (
            <div className="space-y-2">
              {exams.data.map((exam) => (
                <label key={exam.code} className="flex min-h-12 items-center gap-3 rounded-xl border border-line px-3">
                  <input type="radio" name="targetExam" value={exam.code} className="size-5" defaultChecked={session.profile.targetExam === exam.code} />
                  <span className="font-semibold">{exam.name}</span>
                </label>
              ))}
            </div>
          ) : null}
          {hint("targetExam")}
        </fieldset>

        <div>
          <label htmlFor="examYear" className="label">
            Exam year
          </label>
          <select id="examYear" name="examYear" className="field" defaultValue={session.profile.examYear}>
            {examYearOptions().map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
        </div>

        <fieldset>
          <legend className="label">Are you under 18?</legend>
          <div className="flex gap-2">
            {[
              { value: true, text: "Yes" },
              { value: false, text: "No" },
            ].map((opt) => (
              <label key={opt.text} className="flex min-h-12 flex-1 items-center gap-3 rounded-xl border border-line px-3">
                <input type="radio" name="isUnder18" className="size-5" checked={under18 === opt.value} onChange={() => setUnder18(opt.value)} />
                <span className="font-semibold">{opt.text}</span>
              </label>
            ))}
          </div>
          {hint("isUnder18")}
        </fieldset>

        {under18 ? (
          <div className="rounded-xl bg-brand-50 p-3">
            <p className="text-sm">
              Because you are under 18, a parent or guardian needs to agree to you using Edumart and to how we handle your information. Please show them our{" "}
              <a href="/privacy" target="_blank" className="font-semibold underline">
                privacy policy
              </a>
              .
            </p>
            <label className="mt-2 flex min-h-12 items-start gap-3">
              <input type="checkbox" name="guardianConsent" className="mt-1 size-5 shrink-0" />
              <span className="text-sm font-semibold">My parent or guardian has read this and agrees.</span>
            </label>
            {hint("guardianConsent")}
          </div>
        ) : null}

        <div>
          <label className="flex min-h-12 items-start gap-3">
            <input type="checkbox" name="termsAccepted" className="mt-1 size-5 shrink-0" />
            <span className="text-sm">
              I accept the{" "}
              <a href="/terms" target="_blank" className="font-semibold underline">
                terms
              </a>{" "}
              and{" "}
              <a href="/privacy" target="_blank" className="font-semibold underline">
                privacy policy
              </a>
              .
            </span>
          </label>
          {hint("termsAccepted")}
        </div>

        {message ? (
          <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm font-semibold text-danger">
            {message}
          </p>
        ) : null}
        <button type="submit" className="btn-primary w-full" disabled={busy}>
          {busy ? "Saving…" : "Continue"}
        </button>
      </form>
    </>
  );
}
