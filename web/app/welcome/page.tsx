"use client";

import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { RequireSession } from "@/components/require-session";
import { AuthShell } from "@/components/auth-shell";
import { ApiError } from "@/lib/api/client";
import { examYearOptions } from "@/lib/format";
import { SessionProvider, useSession } from "@/lib/session";
import { useExams } from "@/lib/use-catalogue";

export default function WelcomePage() {
  return (
    <SessionProvider>
      <RequireSession allowIncomplete>
        <AuthShell>
          <SetupForm />
        </AuthShell>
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
      <p id={`${field}-error`} role="alert" className="mt-1.5 text-13 font-semibold text-wrong">
        {errors[field]}
      </p>
    ) : null;

  return (
    <>
      <h1 className="title-page lg:text-3xl">Set up your account</h1>
      <p className="mt-1.5 text-sm text-muted">This takes less than a minute.</p>
      <form onSubmit={onSubmit} className="mt-4 space-y-4" noValidate>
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
          {exams.status === "error" ? <p role="alert" className="text-wrong">{exams.message}</p> : null}
          {exams.status === "ready" ? (
            <div className="space-y-2">
              {exams.data.map((exam) => (
                <label key={exam.code} className="choice min-h-15 rounded-[1.25rem]">
                  <input type="radio" name="targetExam" value={exam.code} className="size-5 shrink-0" defaultChecked={session.profile.targetExam === exam.code} />
                  <span className="text-base font-semibold">{exam.name}</span>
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
              <label key={opt.text} className="choice flex-1">
                <input type="radio" name="isUnder18" className="size-5 shrink-0" checked={under18 === opt.value} onChange={() => setUnder18(opt.value)} />
                <span className="text-15 font-semibold">{opt.text}</span>
              </label>
            ))}
          </div>
          {hint("isUnder18")}
        </fieldset>

        {under18 ? (
          <div className="rounded-row bg-lavender-tint p-4">
            <p className="text-sm leading-normal">
              Because you are under 18, a parent or guardian needs to agree to you using Edumart and to how we handle your information. Please show them our{" "}
              <a href="/privacy" target="_blank" className="font-semibold text-violet-deep underline">
                privacy policy
              </a>
              .
            </p>
            <label className="mt-2 flex min-h-11 cursor-pointer items-center gap-3">
              <input type="checkbox" name="guardianConsent" className="size-5.5 shrink-0" />
              <span className="text-sm font-semibold">My parent or guardian has read this and agrees.</span>
            </label>
            {hint("guardianConsent")}
          </div>
        ) : null}

        <div>
          <label className="flex min-h-11 cursor-pointer items-center gap-3">
            <input type="checkbox" name="termsAccepted" className="size-5.5 shrink-0" />
            <span className="text-sm">
              I accept the{" "}
              <a href="/terms" target="_blank" className="font-semibold text-violet-deep underline">
                terms
              </a>{" "}
              and{" "}
              <a href="/privacy" target="_blank" className="font-semibold text-violet-deep underline">
                privacy policy
              </a>
              .
            </span>
          </label>
          {hint("termsAccepted")}
        </div>

        {message ? (
          <p role="alert" className="alert-error">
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
