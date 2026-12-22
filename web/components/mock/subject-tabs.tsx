"use client";

import type { MockSubject } from "@/lib/api/client";

/** One tab per subject of a sitting, each with how many of its questions are answered. */
export function SubjectTabs({ subjects, current, answered, onPick }: { subjects: readonly MockSubject[]; current: string; answered: (slug: string) => number; onPick: (slug: string) => void }) {
  return (
    <div role="group" aria-label="Subjects" className="grid overflow-hidden rounded-row bg-white" style={{ gridTemplateColumns: `repeat(${subjects.length}, minmax(0, 1fr))` }}>
      {subjects.map((s) => {
        const active = s.slug === current;
        const done = answered(s.slug);
        return (
          <button
            key={s.slug}
            type="button"
            aria-pressed={active}
            aria-label={`${s.name}: ${done} of ${s.questionCount} answered`}
            onClick={() => onPick(s.slug)}
            className={`flex min-h-12 min-w-0 flex-col items-center justify-center gap-0.5 border-b-[3px] px-1 py-1.5 text-center ${active ? "border-ink text-ink" : "border-transparent text-muted"}`}
          >
            <span className={`line-clamp-2 text-xs leading-[1.15] break-words hyphens-auto lg:text-13 ${active ? "font-bold" : "font-semibold"}`}>{s.name}</span>
            <span className="text-2xs tabular-nums">
              {done}/{s.questionCount}
            </span>
          </button>
        );
      })}
    </div>
  );
}
