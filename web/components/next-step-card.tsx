"use client";

import Link from "next/link";
import type { Progress } from "@/lib/api/client";
import { describeNext } from "@/lib/progress";
import { useStartSet } from "@/lib/use-start-set";

/** The hero card: the one thing the API suggests doing now. */
export function NextStepCard({ progress }: { progress: Progress }) {
  const card = describeNext(progress);
  const { start, busy, dialog } = useStartSet();
  const { action } = card;
  return (
    <section className="flex flex-col gap-2 rounded-hero bg-lavender p-4.5 lg:gap-2.5 lg:rounded-[1.75rem] lg:p-7" aria-labelledby="next-heading" data-testid="next-step" data-kind={progress.next.kind}>
      <p className="text-13 font-semibold text-ink-soft">{card.eyebrow}</p>
      <h2 id="next-heading" className="font-display text-26 leading-[1.15] font-bold lg:text-[2rem]">
        {card.title}
      </h2>
      <p className="text-13 text-ink-soft lg:text-sm">{card.detail}</p>
      <div className="mt-1.5 flex lg:mt-2">
        {action.kind === "link" ? (
          <Link href={action.href} className="btn-primary btn-sm">
            {card.button}
          </Link>
        ) : (
          <button type="button" className="btn-primary btn-sm" disabled={busy !== null} onClick={() => void start("next", action)}>
            {busy === "next" ? "Building your set…" : card.button}
          </button>
        )}
      </div>
      {dialog}
    </section>
  );
}
