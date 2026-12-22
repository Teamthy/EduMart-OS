"use client";

import type { MockQuestion } from "@/lib/api/client";

type Props = {
  questions: readonly MockQuestion[];
  /** The number shown for the first of these questions. */
  firstNumber?: number;
  currentId: string;
  answered: (id: string) => boolean;
  flagged: (id: string) => boolean;
  onPick: (id: string) => void;
};

/** The numbered buttons that jump to a question. Flagged wins over answered; the ring marks where you are. */
export function QuestionGrid({ questions, firstNumber = 1, currentId, answered, flagged, onPick }: Props) {
  return (
    <ol className="grid grid-cols-[repeat(auto-fill,minmax(2.75rem,1fr))] gap-2" data-testid="question-grid">
      {questions.map((q, i) => {
        const isCurrent = q.id === currentId;
        const isFlagged = flagged(q.id);
        const isAnswered = answered(q.id);
        const state = [isAnswered ? "answered" : "not answered", isFlagged ? "flagged for review" : "", isCurrent ? "current question" : ""].filter(Boolean).join(", ");
        let tone = "border-border bg-white text-ink";
        if (isFlagged) tone = "border-notice bg-notice-tint text-notice";
        else if (isAnswered) tone = "border-ink bg-ink text-white";
        return (
          <li key={q.id}>
            <button
              type="button"
              onClick={() => onPick(q.id)}
              aria-label={`Question ${firstNumber + i}, ${state}`}
              aria-current={isCurrent ? "true" : undefined}
              data-state={isFlagged ? "flagged" : isAnswered ? "answered" : "open"}
              className={`relative h-11 w-full rounded-xl border text-13 font-semibold ${tone} ${isCurrent ? "outline-3 outline-offset-1 outline-violet" : ""}`}
            >
              {firstNumber + i}
              {/* Flagged is never shown by colour alone. */}
              {isFlagged ? <span aria-hidden className="absolute top-0.5 right-1 text-[0.5625rem] leading-none">⚑</span> : null}
            </button>
          </li>
        );
      })}
    </ol>
  );
}

export function GridLegend() {
  const cell = "inline-block size-4 shrink-0 rounded-[0.3125rem] border";
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs text-muted" aria-label="What the colours mean">
      <li className="flex items-center gap-1.5">
        <span aria-hidden className={`${cell} border-border bg-white`} />
        Not answered
      </li>
      <li className="flex items-center gap-1.5">
        <span aria-hidden className={`${cell} border-ink bg-ink`} />
        Answered
      </li>
      <li className="flex items-center gap-1.5">
        <span aria-hidden className={`${cell} border-notice bg-notice-tint`} />
        Flagged
      </li>
      <li className="flex items-center gap-1.5">
        <span aria-hidden className={`${cell} border-violet bg-white outline-2 outline-violet`} />
        Current
      </li>
    </ul>
  );
}
