"use client";

import { useEffect, useRef, type ReactNode } from "react";

/**
 * A modal dialog on the browser's own <dialog>: focus is held inside it, Escape closes it and
 * the page behind cannot be used. `sheet` draws it rising from the bottom edge on a phone.
 */
export function Modal({ open, onClose, labelledBy, sheet = false, dismissible = true, children }: { open: boolean; onClose: () => void; labelledBy: string; sheet?: boolean; dismissible?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      aria-labelledby={labelledBy}
      onClose={onClose}
      onCancel={(event) => {
        if (!dismissible) event.preventDefault();
      }}
      // A tap on the dimmed page behind lands on the dialog element itself.
      onClick={(event) => {
        if (event.target === ref.current && dismissible) onClose();
      }}
      className={`w-full bg-white p-0 text-ink backdrop:bg-ink/55 ${
        sheet
          ? "mx-auto mt-auto mb-0 max-h-[85dvh] max-w-lg rounded-t-[1.75rem] sm:mb-auto sm:rounded-[1.75rem]"
          : "m-auto max-w-[calc(100%-2.5rem)] rounded-[1.75rem] sm:max-w-md"
      }`}
    >
      {open ? children : null}
    </dialog>
  );
}
