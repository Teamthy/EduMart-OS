import Link from "next/link";
import { SectionHeading } from "./parts";

const QUESTIONS: { q: string; a: string }[] = [
  {
    q: "Is Edumart free?",
    a: "Yes. Practice is free today. Paid plans with more, such as mock exams and offline practice, will come later, and their prices are not set yet.",
  },
  {
    q: "Do I need data to use it?",
    a: "Yes, for now. Pages are small so they use little data. Offline practice is planned for paid plans.",
  },
  {
    q: "Where do the questions come from?",
    a: "Today they are original sample questions written for Edumart, and they are labelled as samples. Past papers will be added only where Edumart has permission to use them. Every question lists its source.",
  },
  {
    q: "Will it work on my phone?",
    a: "Edumart is built for low-cost Android phones and small screens, and it opens in your browser with nothing to install. It also works on a laptop.",
  },
  {
    q: "How do I pay?",
    a: "There is nothing to pay yet. When plans launch, payment will be by card, bank transfer or USSD through Paystack.",
  },
  {
    q: "I am under 18. Can I sign up?",
    a: "Yes, with a parent's or guardian's permission. Edumart keeps only what it needs: your first name, your email address, your exam and subjects, and your practice results.",
  },
];

export function Questions() {
  return (
    <section id="questions" aria-labelledby="questions-heading" className="page flex scroll-mt-4 flex-col gap-5">
      <SectionHeading id="questions-heading" label="Questions" title="Things students ask first" />
      <ul className="grid gap-3 md:grid-cols-2 lg:gap-4">
        {QUESTIONS.map((item) => (
          <li key={item.q} className="flex flex-col gap-1.5 rounded-hero bg-white p-5">
            <h3 className="font-display text-base leading-snug font-bold">{item.q}</h3>
            <p className="text-sm leading-normal text-muted">{item.a}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function ClosingCall({ tryHref }: { tryHref: string }) {
  return (
    <section aria-labelledby="closing-heading" className="page">
      <div className="flex flex-col items-center gap-3 rounded-[1.75rem] bg-lavender px-5 py-9 text-center lg:rounded-[2rem] lg:py-14">
        <h2 id="closing-heading" className="max-w-[26rem] font-display text-26 leading-tight font-bold lg:text-[2rem]">
          Your first ten questions are one tap away
        </h2>
        <p className="text-sm text-ink-soft lg:text-15">No sign-up, no payment. See how you do, then decide.</p>
        <div className="mt-2 flex w-full flex-col gap-2 sm:w-auto sm:flex-row sm:gap-2.5">
          <Link href={tryHref} prefetch={false} className="btn-primary">
            Try a free practice set
          </Link>
          <Link href="/sign-up" className="btn-secondary">
            Create account
          </Link>
        </div>
      </div>
    </section>
  );
}
