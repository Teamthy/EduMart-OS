"use client";

import { RichText } from "@/components/rich-text";
import type { Passage } from "@/lib/api/client";

export type PreviewOption = { label: string; body: string; lang?: string; dir?: "ltr" | "rtl"; isCorrect: boolean };

/**
 * A question drawn the way a student sees it once they have answered: the same text renderer,
 * the same option rows, the key marked and the explanation underneath.
 */
export function QuestionPreview({
  stem,
  options,
  explanation,
  lang,
  dir,
  passage,
}: {
  stem: string;
  options: PreviewOption[];
  explanation: string;
  lang: string;
  dir: "ltr" | "rtl";
  passage?: Passage;
}) {
  return (
    <div className="flex flex-col gap-3" data-testid="preview">
      {passage ? (
        <details open className="rounded-[1.25rem] bg-sky px-4 py-3.5">
          <summary className="min-h-6 cursor-pointer text-xs font-bold">{passage.title || "Read the passage"}</summary>
          <RichText source={passage.body} lang={passage.lang} dir={passage.dir} className="mt-1.5 text-sm leading-[1.55]" />
        </details>
      ) : null}

      {stem.trim() ? (
        <div className="text-lg leading-[1.45] font-medium" data-testid="preview-stem">
          <RichText source={stem} lang={lang} dir={dir} />
        </div>
      ) : (
        <p className="text-muted">The question will appear here as you type.</p>
      )}

      {options.length > 0 ? (
        <ul className="space-y-2" data-testid="preview-options">
          {options.map((o) => (
            <li
              key={o.label}
              className={`flex min-h-12.5 flex-wrap items-center gap-x-3 gap-y-0.5 rounded-row border px-4 py-1.5 text-15 leading-[1.35] ${
                o.isCorrect ? "border-correct bg-correct-tint ring-1 ring-correct" : "border-border bg-white"
              }`}
            >
              <span aria-hidden className={`w-4 shrink-0 font-bold ${o.isCorrect ? "text-correct" : "text-muted"}`}>
                {o.label}
              </span>
              <span className="sr-only">Option {o.label}:</span>
              <RichText source={o.body} lang={o.lang ?? lang} dir={o.dir ?? dir} className="min-w-0 flex-1" />
              {o.isCorrect ? <span className="shrink-0 text-13 font-semibold text-correct">✓ Correct answer</span> : null}
            </li>
          ))}
        </ul>
      ) : null}

      {explanation.trim() ? (
        <section className="flex flex-col gap-1.5 rounded-row bg-white px-4 py-3.5" data-testid="preview-explanation">
          <h3 className="font-display text-15 font-bold">Explanation</h3>
          {/* As on the student's screen: the explanation of an Arabic question is read as English. */}
          <RichText source={explanation} lang={lang === "ar" ? "en" : lang} className="text-sm leading-[1.55] text-ink-soft" />
        </section>
      ) : null}
    </div>
  );
}
