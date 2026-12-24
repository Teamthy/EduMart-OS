"use client";

import Link from "next/link";
import { useId, useState, type FormEvent } from "react";
import { Icon } from "@/components/icons";
import { Modal } from "@/components/mock/modal";
import { ApiError, unwrap, type ReportReason } from "@/lib/api/client";
import { NOTE_MAX, REPORT_REASONS, reportProblem } from "@/lib/reports";
import { api } from "@/lib/session";

/**
 * "Report a problem" under a question's explanation. A reviewer reads every report and the
 * student finds the answer under Profile. Only shown to signed-in students: a report needs
 * someone to answer to.
 */
export function ReportProblem({ questionId }: { questionId: string }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sent, setSent] = useState(false);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const problem = reportProblem(reason, note);
    if (problem || !reason) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await unwrap(api.POST("/v1/questions/{questionId}/reports", { params: { path: { questionId } }, body: { reason, note: note.trim() } }));
      setSent(true);
      setOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Something went wrong. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return (
      <p role="status" className="flex items-start gap-2 text-13 text-muted" data-testid="report-sent">
        <Icon name="check" size={16} className="mt-0.5 shrink-0 text-correct" />
        <span>
          Thank you. A reviewer will look at it.{" "}
          <Link href="/profile/reports" className="font-semibold text-violet underline">
            See your reports
          </Link>
        </span>
      </p>
    );
  }

  return (
    <>
      <button type="button" className="inline-flex min-h-11 items-center gap-1.5 self-start text-13 font-semibold text-muted underline" onClick={() => setOpen(true)}>
        <Icon name="flag" size={16} />
        Report a problem
      </button>
      <Modal open={open} onClose={() => setOpen(false)} labelledBy={id} sheet>
        <form className="flex flex-col gap-3 p-5" onSubmit={(e) => void submit(e)} noValidate>
          <h2 id={id} className="font-display text-xl font-bold">
            Report a problem
          </h2>
          <fieldset className="min-w-0">
            <legend className="label">What is wrong with this question?</legend>
            <div className="flex flex-col gap-1.5">
              {REPORT_REASONS.map((r) => (
                <label key={r.value} className="choice min-h-12 text-15">
                  <input
                    type="radio"
                    name={`${id}-reason`}
                    value={r.value}
                    checked={reason === r.value}
                    onChange={() => {
                      setReason(r.value);
                      setError(null);
                    }}
                    className="size-5 shrink-0 accent-violet"
                  />
                  {r.label}
                </label>
              ))}
            </div>
          </fieldset>
          <div>
            <label htmlFor={`${id}-note`} className="label">
              Tell us more {reason === "other" ? "" : <span className="font-normal text-muted">(optional)</span>}
            </label>
            <textarea
              id={`${id}-note`}
              className="field py-3"
              rows={3}
              maxLength={NOTE_MAX}
              value={note}
              onChange={(e) => {
                setNote(e.target.value);
                setError(null);
              }}
              aria-describedby={error ? `${id}-error` : undefined}
            />
          </div>
          {error ? (
            <p id={`${id}-error`} role="alert" className="text-13 font-semibold text-wrong">
              {error}
            </p>
          ) : null}
          <div className="mt-1 flex gap-2">
            <button type="button" className="btn-secondary flex-1" onClick={() => setOpen(false)} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="btn-primary flex-1" disabled={busy}>
              {busy ? "Sending…" : "Send report"}
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
