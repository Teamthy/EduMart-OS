import Link from "next/link";
import { NotYetPill, SectionHeading, StatusTag, Ticks } from "./parts";

export function ForClasses() {
  return (
    <section id="for-classes" aria-labelledby="classes-heading" className="page flex scroll-mt-4 flex-col gap-5">
      <SectionHeading id="classes-heading" label="For classes" title="Teachers and schools can use Edumart too" />
      <div className="grid gap-3 lg:grid-cols-2 lg:gap-4">
        <div className="flex flex-col gap-3 rounded-hero bg-white p-5 lg:p-6">
          <StatusTag>Coming later</StatusTag>
          <h3 className="font-display text-lg font-bold">For teachers</h3>
          <p className="text-sm leading-normal text-muted">Set a test in minutes and see how each learner did.</p>
          <Ticks items={["Classes joined with a code", "Timed tests with a closing date", "Results by learner and by question"]} />
        </div>
        <div className="flex flex-col gap-3 rounded-hero bg-mint p-5 lg:p-6">
          <StatusTag tone="onColour">Coming later</StatusTag>
          <h3 className="font-display text-lg font-bold">For schools</h3>
          <p className="text-sm leading-normal text-ink-soft">Follow every cohort in one place and give staff the access they need.</p>
          <Ticks items={["Add learners in bulk from a list", "Admin and teacher roles", "Reports by cohort and subject"]} />
        </div>
      </div>
    </section>
  );
}

const PAID_POINTS = ["No daily limit", "Timed mock exams", "Offline downloads"];

export function Plans() {
  return (
    <section id="plans" aria-labelledby="plans-heading" className="scroll-mt-0 bg-white py-10 lg:py-14">
      <div className="page flex flex-col gap-6 lg:gap-8">
        <SectionHeading id="plans-heading" label="Plans" title="Start free. Upgrade when you are ready." centred>
          Practice is free today. Paid plans are not on sale yet; when they are, you will be able to pay by card, bank transfer or USSD through Paystack.
        </SectionHeading>
        <ul className="grid gap-3 lg:grid-cols-3 lg:items-stretch lg:gap-4">
          <li className="flex flex-col gap-3 rounded-hero bg-ground p-5 lg:p-6">
            <h3 className="font-display text-lg font-bold">Free</h3>
            <p className="flex flex-wrap items-baseline gap-x-2">
              <span className="font-display text-3xl leading-none font-bold">₦0</span>
              <span className="text-13 text-muted">for as long as you like</span>
            </p>
            <Ticks items={["Practice by topic", "Worked answers", "Review of the questions you miss", "A daily question limit once paid plans launch"]} />
            <Link href="/sign-up" className="btn-secondary btn-sm mt-auto">
              Start free
            </Link>
          </li>
          <li className="flex flex-col gap-3 rounded-hero bg-lavender p-5 lg:p-6">
            <span className="self-start rounded-full bg-ink px-2.5 py-1 text-2xs font-bold tracking-[0.04em] text-white uppercase">Best for this year&apos;s candidates</span>
            <h3 className="font-display text-lg font-bold">Exam season</h3>
            <p className="flex flex-col gap-0.5">
              <span className="font-display text-22 leading-tight font-bold">Price to be announced</span>
              <span className="text-13 text-ink-soft">One payment, valid until your exams end</span>
            </p>
            <Ticks items={PAID_POINTS} />
            <div className="mt-auto flex flex-col">
              <NotYetPill />
            </div>
          </li>
          <li className="flex flex-col gap-3 rounded-hero bg-ground p-5 lg:p-6">
            <h3 className="font-display text-lg font-bold">Monthly</h3>
            <p className="flex flex-col gap-0.5">
              <span className="font-display text-22 leading-tight font-bold">Price to be announced</span>
              <span className="text-13 text-muted">Paid month by month</span>
            </p>
            <Ticks items={PAID_POINTS} />
            <div className="mt-auto flex flex-col">
              <NotYetPill />
            </div>
          </li>
        </ul>
      </div>
    </section>
  );
}
