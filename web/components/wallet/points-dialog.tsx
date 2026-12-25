"use client";

import Link from "next/link";
import { useEffect, useId, useRef } from "react";
import { formatPoints } from "@/lib/format";
import { shortfall, untilReset, type PointsAsk } from "@/lib/wallet/cost";

export type PointsChoice = "points" | "free" | "cancel";

function words(ask: PointsAsk): { title: string; text: string } {
  if (ask.choice) {
    const { free, requested } = ask.choice;
    return {
      title: `Only ${free} free ${free === 1 ? "question" : "questions"} left today`,
      text: `You asked for ${requested}. The other ${requested - free} cost points.`,
    };
  }
  if (ask.what === "mock") return { title: "This mock exam costs points", text: "You have used your free mock exam. The points are taken when the exam starts and do not come back if you leave it." };
  return { title: "This practice set costs points", text: "You have used today’s free questions." };
}

/**
 * Asks before points are spent: the cost, what the student holds and what would be left. The
 * button that spends names the number. With too few points there is no such button, only the way
 * to get more. It is its own <dialog> so that no exam screen shares a file with it.
 */
export function PointsDialog({ ask, problem, working, onChoose }: { ask: PointsAsk; problem?: string; working?: PointsChoice; onChoose: (choice: PointsChoice) => void }) {
  const id = useId();
  const ref = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const missing = shortfall(ask);
  const { title, text } = words(ask);
  const busy = working !== undefined;

  useEffect(() => {
    const dialog = ref.current;
    // Also after every change: a browser closes a dialog on a second Escape whatever the page says.
    if (dialog && !dialog.open) dialog.showModal();
  });
  // Focus starts on the heading, never on the button that spends, and goes back there when the
  // question changes.
  useEffect(() => {
    heading.current?.focus();
  }, [title, ask.cost, ask.balance]);

  const facts: [string, string][] = [
    ["Cost", formatPoints(ask.cost)],
    ["You have", formatPoints(ask.balance)],
    missing > 0 ? ["You need", `${formatPoints(missing)} more`] : ["Left after", formatPoints(ask.balance - ask.cost)],
  ];

  return (
    <dialog
      ref={ref}
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-text`}
      data-testid="points-dialog"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onChoose("cancel");
      }}
      onClose={() => {
        if (!busy) onChoose("cancel");
      }}
      onClick={(event) => {
        if (event.target === ref.current && !busy) onChoose("cancel");
      }}
      className="m-auto w-full max-w-[calc(100%-2.5rem)] rounded-[1.75rem] bg-white p-0 text-ink backdrop:bg-ink/55 sm:max-w-md"
    >
      <div className="flex flex-col gap-3 p-5">
        <h2 ref={heading} id={`${id}-title`} tabIndex={-1} className="font-display text-xl leading-tight font-bold outline-none">
          {title}
        </h2>
        <p id={`${id}-text`} className="text-sm text-ink-soft">
          {text}
          {ask.resetsAt ? ` More free questions come at midnight, ${untilReset(ask.resetsAt)}.` : ""}
        </p>
        <dl className="rounded-row bg-ground px-4 text-sm">
          {facts.map(([label, value]) => (
            <div key={label} className="flex min-h-11 items-center justify-between gap-3 border-b border-line last:border-b-0">
              <dt className="text-muted">{label}</dt>
              <dd className="text-right font-bold">{value}</dd>
            </div>
          ))}
        </dl>
        {problem ? (
          <p role="alert" className="alert-error">
            {problem}
          </p>
        ) : null}
        <div className="mt-1 flex flex-col gap-2">
          {missing > 0 ? (
            <Link href="/wallet" className="btn-primary">
              Top up
            </Link>
          ) : (
            <button type="button" className="btn-primary" disabled={busy} onClick={() => onChoose("points")}>
              {working === "points" ? "Starting…" : ask.choice ? `All ${ask.choice.requested} for ${formatPoints(ask.cost)}` : `Use ${formatPoints(ask.cost)}`}
            </button>
          )}
          {ask.choice ? (
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => onChoose("free")}>
              {working === "free" ? "Starting…" : ask.choice.free === 1 ? "Use the 1 free one" : `Use the ${ask.choice.free} free ones`}
            </button>
          ) : null}
          <button type="button" className={ask.choice ? "btn-ghost" : "btn-secondary"} disabled={busy} onClick={() => onChoose("cancel")}>
            Not now
          </button>
        </div>
      </div>
    </dialog>
  );
}
