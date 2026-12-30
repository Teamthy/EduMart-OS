import Link from "next/link";
import type { ReactNode } from "react";
import { Icon } from "@/components/icons";
import { BAND, RoundTicks, SectionTitle, StatusTag, WRAP } from "./parts";

const EXAMS: { name: string; text: string; colour: string; href?: string }[] = [
  { name: "JAMB UTME", text: "4 subjects, 2 hours, like the real CBT", colour: "bg-lavender", href: "/exams/utme" },
  { name: "WAEC WASSCE", text: "Objective questions by subject and topic", colour: "bg-orange", href: "/exams/wassce" },
  { name: "NECO SSCE", text: "Same tools, NECO papers", colour: "bg-sky" },
  { name: "Post-UTME", text: "Screening tests by school", colour: "bg-pink" },
];

export function Exams() {
  return (
    <section id="exams" aria-labelledby="exams-heading" className={BAND}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <SectionTitle id="exams-heading">One app, four exams.</SectionTitle>
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {EXAMS.map((exam) => {
            const body = (
              <>
                <StatusTag>{exam.href ? "Available" : "Coming later"}</StatusTag>
                <h3 className="font-display text-lg leading-tight font-bold">{exam.name}</h3>
                <p className="text-13 leading-snug text-ink-soft">{exam.text}</p>
              </>
            );
            const box = `flex h-full flex-col gap-1.5 rounded-hero p-4 text-ink ${exam.colour}`;
            return (
              <li key={exam.name}>
                {exam.href ? (
                  <Link href={exam.href} className={`${box} no-underline`}>
                    {body}
                  </Link>
                ) : (
                  <div className={box}>{body}</div>
                )}
              </li>
            );
          })}
        </ul>
      </div>
    </section>
  );
}

const MINI = "flex flex-col rounded-row bg-white p-3.5 text-ink";

function FeatureCard({ colour, label, later, title, text, children }: { colour: string; label: string; later?: boolean; title: string; text: string; children: ReactNode }) {
  return (
    <li className={`flex flex-col gap-4 rounded-hero p-5 ${colour}`}>
      <div className="flex flex-col gap-1.5">
        <p className="flex flex-wrap items-center gap-2 text-2xs font-bold tracking-[0.08em] uppercase">
          {label}
          {later ? <StatusTag>Coming later</StatusTag> : null}
        </p>
        <h3 className="font-display text-22 leading-tight font-bold lg:text-26">{title}</h3>
        <p className="text-sm leading-normal text-ink-soft lg:text-15">{text}</p>
      </div>
      <div className="mt-auto">{children}</div>
    </li>
  );
}

function PracticeMini() {
  return (
    <div role="img" aria-label="Example question: simplify 2 cubed times 2 to the power 4. Option A, 2 to the power 7, is marked correct." className={`${MINI} gap-2`}>
      <p className="text-15 font-medium">
        Simplify 2<sup>3</sup> × 2<sup>4</sup>
      </p>
      <div className="flex min-h-11 items-center gap-3 rounded-row border-2 border-correct bg-correct-tint px-4">
        <span className="font-bold text-correct">A</span>
        <span className="flex-1">
          2<sup>7</sup>
        </span>
        <span className="flex items-center gap-1 text-13 font-semibold text-correct">
          <Icon name="check" size={16} strokeWidth={2.5} />
          Correct
        </span>
      </div>
      <div className="flex min-h-11 items-center gap-3 rounded-row border border-border px-4">
        <span className="font-bold">B</span>
        <span>
          2<sup>12</sup>
        </span>
      </div>
    </div>
  );
}

const FLAGGED = new Set([7, 11]);
const ANSWERED_UP_TO = 13;

function MockMini() {
  return (
    <div
      role="img"
      aria-label="Example of the mock exam screen: Physics, question 14 of 40, a countdown showing 1 hour 42 minutes, and a grid of question numbers with answered and flagged questions marked."
      className={`${MINI} gap-3`}
    >
      <div className="flex items-center justify-between gap-2">
        <p className="text-13 font-semibold">Physics · 14 of 40</p>
        <p className="rounded-full bg-ink px-3 py-1 font-display text-sm font-bold text-white tabular-nums">1:42:18</p>
      </div>
      <div className="grid grid-cols-8 gap-1.5">
        {Array.from({ length: 16 }, (_, i) => i + 1).map((n) => (
          <span
            key={n}
            className={`grid h-8 place-items-center rounded-lg text-xs font-semibold ${
              FLAGGED.has(n) ? "bg-notice-tint text-notice" : n <= ANSWERED_UP_TO ? "bg-ink text-white" : "border border-border text-ink"
            }`}
          >
            {n}
          </span>
        ))}
      </div>
    </div>
  );
}

type MiniRow = { name: string; detail: string; action: string; strong?: boolean };

/** A drawing of a list from a feature that is not built yet. It is labelled as an example. */
function ExampleRows({ describe, rows }: { describe: string; rows: MiniRow[] }) {
  return (
    <div role="img" aria-label={describe} className={`${MINI} gap-1`}>
      <StatusTag tone="grey">Example</StatusTag>
      {rows.map((r, i) => (
        <div key={r.name} className={`flex min-h-12 items-center justify-between gap-3 py-1.5 ${i > 0 ? "border-t border-line" : ""}`}>
          <span className="flex min-w-0 flex-col">
            <span className="text-sm leading-snug font-semibold">{r.name}</span>
            <span className="text-xs text-muted">{r.detail}</span>
          </span>
          <span className={`shrink-0 rounded-full px-3 py-1.5 text-xs font-bold whitespace-nowrap ${r.strong ? "bg-ink text-white" : "bg-track text-ink"}`}>{r.action}</span>
        </div>
      ))}
    </div>
  );
}

export function Features() {
  return (
    <section id="features" aria-labelledby="features-heading" className={`bg-white ${BAND}`}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <SectionTitle id="features-heading">Everything the exam asks, practised.</SectionTitle>
        <ul className="grid gap-3 lg:grid-cols-2 lg:gap-4">
          <FeatureCard colour="bg-orange" label="Practice" title="Ten questions, six minutes." text="Pick a subject and a topic. Every answer comes with the working, step by step.">
            <PracticeMini />
          </FeatureCard>
          <FeatureCard colour="bg-mint" label="Mock exams" title="Meet the exam before exam day." text="Subject tabs, a question grid and a countdown, just like the real computer-based test.">
            <MockMini />
          </FeatureCard>
          <FeatureCard colour="bg-sky" label="Past questions" later title="Every year, one tap away." text="Sit a whole year's paper against the clock, or practise it with answers switched on.">
            <ExampleRows
              describe="Example of the past questions list: JAMB 2023 Mathematics and WAEC 2022 Mathematics, each with an Open button."
              rows={[
                { name: "JAMB 2023 · Mathematics", detail: "40 questions · your best 31", action: "Open", strong: true },
                { name: "WAEC 2022 · Mathematics", detail: "50 questions · not started", action: "Open" },
              ]}
            />
          </FeatureCard>
          <FeatureCard colour="bg-pink" label="Offline" title="No data? Keep going." text="Download practice sets on Wi-Fi after your first top-up. Your answers sync when you are back online.">
            <ExampleRows
              describe="Example of the downloads list: Physics JAMB 2024 can be downloaded at 1.4 megabytes, and Mathematics JAMB 2023 is already on this phone."
              rows={[
                { name: "Physics · JAMB 2024", detail: "40 questions", action: "Get 1.4 MB", strong: true },
                { name: "Mathematics · JAMB 2023", detail: "40 questions", action: "On this phone" },
              ]}
            />
          </FeatureCard>
        </ul>
      </div>
    </section>
  );
}

export function Reasons() {
  return (
    <section aria-labelledby="reasons-heading" className={`bg-ink text-white ${BAND}`}>
      <div className={`${WRAP} flex flex-col gap-8 lg:flex-row lg:items-center lg:gap-12`}>
        <SectionTitle id="reasons-heading" className="lg:flex-[1.15]">
          More than a pile of past questions.
        </SectionTitle>
        <div className="lg:flex-1">
          <RoundTicks
            onInk
            badges={["bg-pink", "bg-orange", "bg-mint", "bg-lavender"]}
            items={["A worked answer for every question", "Shows the topics costing you marks", "Timed and scored on the server", "Small pages for low-end phones"]}
          />
        </div>
      </div>
    </section>
  );
}

const STEPS = [
  { title: "Pick your exam", text: "JAMB or WAEC, and your subjects.", colour: "bg-mint" },
  { title: "Answer ten questions", text: "No sign-up needed for your first set.", colour: "bg-orange" },
  { title: "See what to practise next", text: "Your weak topics, in order.", colour: "bg-lavender" },
];

export function HowItWorks() {
  return (
    <section id="how-it-works" aria-labelledby="how-heading" className={BAND}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <SectionTitle id="how-heading">Start in two minutes.</SectionTitle>
        <ol className="grid gap-3 lg:grid-cols-3">
          {STEPS.map((step, i) => (
            <li key={step.title} className="flex items-center gap-3.5 rounded-[1.75rem] bg-white p-3.5 pr-5 lg:rounded-full">
              <span aria-hidden className={`grid size-11 shrink-0 place-items-center rounded-full font-display text-base font-bold ${step.colour}`}>
                {i + 1}
              </span>
              <div className="flex flex-col">
                <h3 className="text-15 leading-snug font-bold">{step.title}</h3>
                <p className="text-13 leading-snug text-muted">{step.text}</p>
              </div>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
