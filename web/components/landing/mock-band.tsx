import Link from "next/link";
import { SectionHeading, StatusTag, Ticks } from "./parts";

const OPTIONS = [
  { letter: "A", text: "40 m" },
  { letter: "B", text: "50 m", chosen: true },
  { letter: "C", text: "20 m" },
  { letter: "D", text: "100 m" },
];

const ANSWERED = new Set([1, 2, 3, 4, 5, 6, 7, 9, 10, 12, 13]);
const FLAGGED = new Set([8, 11]);
const CURRENT = 14;

function cell(n: number): string {
  if (n === CURRENT) return "border-2 border-violet bg-lavender-tint text-ink";
  if (FLAGGED.has(n)) return "border border-notice bg-notice-tint text-notice";
  if (ANSWERED.has(n)) return "border border-ink bg-ink text-white";
  return "border border-border bg-white text-ink";
}

/** A drawing of the mock exam screen. Nothing in it can be pressed. */
function ExamCard() {
  return (
    <div
      role="img"
      aria-label="Example of the mock exam screen: Physics, question 14 of 40, a countdown showing 1 hour 42 minutes, four options, and a grid of question numbers with answered and flagged questions marked."
      className="flex flex-col gap-3 rounded-hero bg-white p-4 text-ink lg:p-5"
    >
      <div className="flex items-center justify-between gap-2">
        <p className="text-13 font-semibold">Physics · Question 14 of 40</p>
        <p className="font-display text-base font-bold tabular-nums">1:42:18</p>
      </div>
      <p className="text-sm leading-snug font-medium lg:text-15">
        A body starts from rest and accelerates uniformly at 4 m/s<sup>2</sup>. How far does it travel in 5 s?
      </p>
      <div className="grid grid-cols-2 gap-2">
        {OPTIONS.map((o) => (
          <div key={o.letter} className={`flex min-h-11 items-center gap-2.5 rounded-row px-3.5 text-sm ${o.chosen ? "border-2 border-violet bg-lavender-tint" : "border border-border"}`}>
            <span className="font-bold">{o.letter}</span>
            <span>{o.text}</span>
          </div>
        ))}
      </div>
      <div className="grid grid-cols-8 gap-1.5">
        {Array.from({ length: 24 }, (_, i) => i + 1).map((n) => (
          <span key={n} className={`grid h-8 place-items-center rounded-lg text-xs font-semibold ${cell(n)}`}>
            {n}
          </span>
        ))}
      </div>
      <p className="text-xs text-muted">Example screen. Dark: answered. Amber: flagged to check again.</p>
    </div>
  );
}

export function MockBand() {
  return (
    <section id="mock-exams" aria-labelledby="mock-heading" className="bg-ink py-10 text-white lg:py-14">
      <div className="page flex flex-col gap-7 lg:flex-row lg:items-center lg:gap-12">
        <div className="flex flex-col gap-4 lg:flex-1">
          <StatusTag tone="onInk">Coming soon</StatusTag>
          <SectionHeading id="mock-heading" label="Mock exams" title="Meet the exam before exam day" tone="onInk">
            The mock runs like the real computer-based test, so nothing about the screen surprises you on the day.
          </SectionHeading>
          <Ticks
            tone="onInk"
            items={[
              "The timer is kept on the server and cannot be paused",
              "Answers are saved as you go and survive a dropped connection",
              "Keyboard shortcuts on a laptop: A to D, N and P",
            ]}
          />
          <Link href="/sign-up" className="btn-secondary mt-1 self-start border-white">
            See a mock exam
          </Link>
        </div>
        <div className="lg:flex-1">
          <ExamCard />
        </div>
      </div>
    </section>
  );
}
