"use client";

import { useId, useState, type FormEvent, type ReactNode } from "react";
import { Modal } from "./modal";

/** Asks before something that matters. `children` says what will happen. */
export function ConfirmDialog({
  open,
  title,
  confirmLabel,
  busy = false,
  error,
  onConfirm,
  onCancel,
  children,
}: {
  open: boolean;
  title: string;
  confirmLabel: string;
  busy?: boolean;
  error?: string | null;
  onConfirm: () => void;
  onCancel: () => void;
  children?: ReactNode;
}) {
  const id = useId();
  return (
    <Modal open={open} onClose={onCancel} labelledBy={id}>
      <div className="flex flex-col gap-3 p-5">
        <h2 id={id} className="font-display text-xl font-bold">
          {title}
        </h2>
        <div className="text-sm text-ink-soft">{children}</div>
        {error ? (
          <p role="alert" className="alert-error">
            {error}
          </p>
        ) : null}
        <div className="mt-1 flex flex-wrap justify-end gap-2">
          <button type="button" className="btn-secondary btn-sm" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
          <button type="button" className="btn-primary btn-sm" onClick={onConfirm} disabled={busy}>
            {busy ? "Working…" : confirmLabel}
          </button>
        </div>
      </div>
    </Modal>
  );
}

/** Asks for a note before an action. By default for sending a question back, where the editor reads it on the draft. */
export function NoteDialog({
  open,
  title,
  busy = false,
  error,
  label = "What needs to change?",
  hint = "The writer sees this note on the draft.",
  confirmLabel = "Send back",
  missingText = "Say what needs to change.",
  maxLength = 1000,
  onSubmit,
  onCancel,
}: {
  open: boolean;
  title: string;
  busy?: boolean;
  error?: string | null;
  label?: string;
  hint?: string;
  confirmLabel?: string;
  missingText?: string;
  maxLength?: number;
  onSubmit: (note: string) => void;
  onCancel: () => void;
}) {
  const id = useId();
  const [note, setNote] = useState("");
  const [missing, setMissing] = useState(false);
  const problem = missing ? missingText : error;

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!note.trim()) {
      setMissing(true);
      document.getElementById(`${id}-note`)?.focus();
      return;
    }
    setMissing(false);
    onSubmit(note.trim());
  }

  return (
    <Modal open={open} onClose={onCancel} labelledBy={id}>
      <form className="flex flex-col gap-3 p-5" onSubmit={submit} noValidate>
        <h2 id={id} className="font-display text-xl font-bold">
          {title}
        </h2>
        <div>
          <label htmlFor={`${id}-note`} className="label">
            {label}
          </label>
          <textarea
            id={`${id}-note`}
            className="field py-3"
            rows={4}
            maxLength={maxLength}
            value={note}
            onChange={(e) => {
              setNote(e.target.value);
              setMissing(false);
            }}
            aria-invalid={problem ? true : undefined}
            aria-describedby={problem ? `${id}-error` : `${id}-hint`}
            autoFocus
          />
          <p id={`${id}-hint`} className="mt-1 text-xs text-muted">
            {hint}
          </p>
          {problem ? (
            <p id={`${id}-error`} role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {problem}
            </p>
          ) : null}
        </div>
        <div className="mt-1 flex flex-wrap justify-end gap-2">
          <button type="button" className="btn-secondary btn-sm" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className="btn-primary btn-sm" disabled={busy}>
            {busy ? "Sending…" : confirmLabel}
          </button>
        </div>
      </form>
    </Modal>
  );
}
