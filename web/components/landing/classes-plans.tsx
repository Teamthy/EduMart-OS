import Link from "next/link";
import type { Pricing } from "@/lib/api/client";
import { formatNaira, formatPoints } from "@/lib/format";
import { BAND, RoundTicks, SectionTitle, StatusTag, Ticks, WRAP } from "./parts";

export function ForClasses() {
  return (
    <section id="for-classes" aria-labelledby="classes-heading" className={`bg-mint ${BAND}`}>
      <div className={`${WRAP} flex flex-col gap-8 lg:flex-row lg:items-center lg:gap-12`}>
        <div className="flex flex-col gap-3 lg:flex-[1.15]">
          <p className="flex flex-wrap items-center gap-2 text-2xs font-bold tracking-[0.08em] uppercase">
            For classes
            <StatusTag>Coming later</StatusTag>
          </p>
          <SectionTitle id="classes-heading" className="max-w-[9.5em]">
            Teachers and schools, too.
          </SectionTitle>
          <p className="max-w-[35rem] text-base leading-normal text-ink-soft lg:text-lg">Set a test from past questions in minutes, and follow every learner and cohort in one place.</p>
          {/* There is nowhere to send a school yet, so this is not a link. */}
          <button type="button" disabled className="mt-2 inline-flex min-h-13 cursor-not-allowed items-center gap-2.5 self-start rounded-full bg-ink px-5 text-15 whitespace-nowrap sm:px-6 sm:text-base font-semibold text-white">
            Tell us about your school
            <span className="rounded-full bg-white px-2 py-1 text-2xs leading-none font-bold whitespace-nowrap text-ink">Coming later</span>
          </button>
        </div>
        <div className="lg:flex-1">
          <RoundTicks badges={["bg-white"]} items={["Classes joined with a code", "Results by learner and by question", "Add learners in bulk from a list", "Reports by cohort and subject"]} />
        </div>
      </div>
    </section>
  );
}

const CARD = "flex flex-col gap-4 rounded-hero p-6";
const PLAN_BUTTON = "mt-auto inline-flex min-h-13 w-full items-center justify-center rounded-full px-4 py-2 text-center text-base font-semibold no-underline";

/** The prices the page quotes. The server's are used; these stand in when it cannot be reached. */
export type Prices = Pick<
  Pricing,
  "pointsPerNaira" | "topupMinNaira" | "freeQuestionsPerDay" | "freeMockExams" | "pointsPerExtraQuestion" | "pointsPerSittingMock" | "pointsPerSubjectMock" | "purchasable"
>;
export const FALLBACK_PRICES: Prices = {
  pointsPerNaira: 1,
  topupMinNaira: 200,
  freeQuestionsPerDay: 20,
  freeMockExams: 1,
  pointsPerExtraQuestion: 1,
  pointsPerSittingMock: 50,
  pointsPerSubjectMock: 20,
  purchasable: true,
};

export function Plans({ prices: p }: { prices: Prices }) {
  const mocks = p.freeMockExams === 1 ? "one mock exam" : `${p.freeMockExams} mock exams`;
  const costs = [
    { what: "A question after your free ones", points: p.pointsPerExtraQuestion },
    { what: "A mock exam in one subject", points: p.pointsPerSubjectMock },
    { what: "A full mock exam", points: p.pointsPerSittingMock },
  ];
  return (
    <section id="plans" aria-labelledby="plans-heading" className={BAND}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <div className="flex flex-col gap-3">
          <SectionTitle id="plans-heading">Free, then your choice.</SectionTitle>
          <p className="max-w-[38rem] text-base leading-normal text-muted lg:text-lg" data-testid="offer">
            Start free with {p.freeQuestionsPerDay} questions a day and {mocks}. Top up from {formatNaira(p.topupMinNaira)} when you want more. Points never expire.
          </p>
        </div>
        <ul className="grid gap-3 lg:grid-cols-3 lg:items-stretch lg:gap-4">
          <li className={`${CARD} bg-white`}>
            <h3 className="font-display text-lg font-bold">Free</h3>
            <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span className="font-display text-[2.25rem] leading-none font-bold">₦0</span>
              <span className="text-13 text-muted">for as long as you like</span>
            </p>
            <Ticks items={[`${p.freeQuestionsPerDay} practice questions every day`, `${mocks.charAt(0).toUpperCase()}${mocks.slice(1)} to try`, "Worked answers", "Your weak topics"]} />
            <Link href="/sign-up" className={`${PLAN_BUTTON} bg-ground text-ink active:bg-lavender-tint`}>
              Start free
            </Link>
          </li>
          <li className={`${CARD} bg-lavender`}>
            <h3 className="font-display text-lg font-bold">Top up</h3>
            <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span className="font-display text-[2.25rem] leading-none font-bold">{formatNaira(p.topupMinNaira)}</span>
              <span className="text-13 text-ink-soft">or more, when you want</span>
            </p>
            <Ticks items={[`₦1 gives you ${formatPoints(p.pointsPerNaira)}`, "Points never expire", "Practice sets to use offline", "No monthly payment"]} />
            {p.purchasable ? (
              <Link href="/sign-up" className={`${PLAN_BUTTON} bg-ink text-white active:bg-ink-soft`}>
                Create an account
              </Link>
            ) : (
              <p className="mt-auto text-sm font-semibold">Topping up opens soon. Practice is free today.</p>
            )}
          </li>
          <li className={`${CARD} bg-white`}>
            <h3 className="font-display text-lg font-bold">What points buy</h3>
            <dl className="flex flex-col text-sm">
              {costs.map((c) => (
                <div key={c.what} className="flex min-h-13 items-center justify-between gap-4 border-b border-line last:border-b-0">
                  <dt>{c.what}</dt>
                  <dd className="font-bold whitespace-nowrap">{formatPoints(c.points)}</dd>
                </div>
              ))}
            </dl>
          </li>
        </ul>
      </div>
    </section>
  );
}
