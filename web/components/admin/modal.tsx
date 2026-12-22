"use client";

import { useEffect, useRef, type ReactNode } from "react";

/**
 * A modal dialog on the browser's own <dialog>: focus is held inside it, Escape closes it and
 * the page behind cannot be used. The admin area keeps its own copy rather than importing the
 * exam screen's: sharing the file makes the bundler split it into a chunk of its own, which
 * every student sitting a mock would then download separately.
 */
export function Modal({ open, onClose, labelledBy, children }: { open: boolean; onClose: () => void; labelledBy: string; children: ReactNode }) {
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
      // A click on the dimmed page behind lands on the dialog element itself.
      onClick={(event) => {
        if (event.target === ref.current) onClose();
      }}
      className="m-auto w-full max-w-[calc(100%-2.5rem)] rounded-[1.75rem] bg-white p-0 text-ink backdrop:bg-ink/55 sm:max-w-lg"
    >
      {open ? children : null}
    </dialog>
  );
}
