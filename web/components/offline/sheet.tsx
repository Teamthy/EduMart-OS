"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";

/** A sheet that rises from the bottom of a phone and sits in the middle of anything wider. */
export function Sheet({ labelledBy, busy, onClose, children }: { labelledBy: string; busy: boolean; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
  });
  return (
    <dialog
      ref={ref}
      aria-labelledby={labelledBy}
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(event) => {
        if (event.target === ref.current && !busy) onClose();
      }}
      className="mx-auto mt-auto mb-0 w-full max-w-full rounded-t-[1.75rem] bg-white p-0 text-ink backdrop:bg-ink/55 sm:mb-auto sm:max-w-md sm:rounded-[1.75rem]"
    >
      <div className="flex flex-col gap-3.5 px-5 pt-6 pb-[max(1rem,env(safe-area-inset-bottom))]">{children}</div>
    </dialog>
  );
}

export function ConfirmDialog({ title, confirmLabel, onConfirm, onCancel, children }: { title: string; confirmLabel: string; onConfirm: () => Promise<void>; onCancel: () => void; children: ReactNode }) {
  const id = useId();
  const [busy, setBusy] = useState(false);
  return (
    <Sheet labelledBy={id} busy={busy} onClose={onCancel}>
      <h2 id={id} className="font-display text-xl leading-tight font-bold">{title}</h2>
      <p className="text-sm text-ink-soft">{children}</p>
      <button
        type="button"
        className="btn-primary"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          void onConfirm();
        }}
      >
        {confirmLabel}
      </button>
      <button type="button" className="btn-ghost" disabled={busy} onClick={onCancel}>Cancel</button>
    </Sheet>
  );
}
