import Link from "next/link";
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

const PAID_POINTS = ["No daily limit", "Timed mock exams", "Offline downloads"];

const CARD = "flex flex-col gap-4 rounded-hero p-6";
const PLAN_BUTTON = "mt-auto inline-flex min-h-13 w-full flex-wrap items-center justify-center gap-x-2.5 gap-y-1 rounded-full px-4 py-2 text-center text-base font-semibold whitespace-nowrap";

function PaidPlan({ name, terms, action, featured = false }: { name: string; terms: string; action: string; featured?: boolean }) {
  return (
    <li className={`${CARD} ${featured ? "bg-lavender" : "bg-white"}`}>
      <h3 className="font-display text-lg font-bold">{name}</h3>
      <p className="flex flex-col gap-1">
        <span className="font-display text-26 leading-none font-bold">Price to be announced</span>
        <span className={`text-13 ${featured ? "text-ink-soft" : "text-muted"}`}>{terms}</span>
      </p>
      <Ticks items={PAID_POINTS} />
      <button type="button" disabled className={`${PLAN_BUTTON} cursor-not-allowed ${featured ? "bg-ink text-white" : "bg-ground text-ink"}`}>
        {action}
        <span className={`rounded-full px-2 py-1 text-2xs leading-none font-bold whitespace-nowrap text-ink ${featured ? "bg-white" : "bg-track"}`}>Coming later</span>
      </button>
    </li>
  );
}

export function Plans() {
  return (
    <section id="plans" aria-labelledby="plans-heading" className={BAND}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <div className="flex flex-col gap-3">
          <SectionTitle id="plans-heading">Free, then your choice.</SectionTitle>
          <p className="max-w-[38rem] text-base leading-normal text-muted lg:text-lg">Paid plans are not on sale yet. When they are, you can pay by card, bank transfer or USSD.</p>
        </div>
        <ul className="grid gap-3 lg:grid-cols-3 lg:items-stretch lg:gap-4">
          <li className={`${CARD} bg-white`}>
            <h3 className="font-display text-lg font-bold">Free</h3>
            <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span className="font-display text-[2.25rem] leading-none font-bold">₦0</span>
              <span className="text-13 text-muted">for as long as you like</span>
            </p>
            <Ticks items={["Practice by topic", "Worked answers", "Weak topics", "Timed mock exams, free for now"]} />
            <Link href="/sign-up" className={`${PLAN_BUTTON} bg-ground text-ink no-underline active:bg-lavender-tint`}>
              Start free
            </Link>
          </li>
          <PaidPlan featured name="Exam season" terms="one payment, until exams end" action="Choose exam season" />
          <PaidPlan name="Monthly" terms="per month" action="Choose monthly" />
        </ul>
      </div>
    </section>
  );
}
