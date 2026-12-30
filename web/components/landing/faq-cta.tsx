import { formatNaira } from "@/lib/format";
import type { Prices } from "./classes-plans";
import { BAND, Mark, SectionTitle, StartButton, WRAP } from "./parts";

const questions = (p: Prices): { q: string; a: string }[] => [
  {
    q: "Is Edumart free?",
    a: `Yes. Every day you get ${p.freeQuestionsPerDay} practice questions free, with worked answers. If you want more, you top up points from ${formatNaira(p.topupMinNaira)}. There is no monthly payment.`,
  },
  {
    q: "Do I need data?",
    a: "Only a little. After your first top-up you can also download practice sets and answer them with no connection. Mock exams always need one.",
  },
  {
    q: "Where do the questions come from?",
    a: "Today they are original sample questions written for Edumart, and they are labelled as samples. Past papers will be added only where Edumart has permission to use them. Every question lists its source.",
  },
  {
    q: "I am under 18. Can I sign up?",
    a: "Yes, with a parent's or guardian's permission. Edumart keeps only what it needs: your first name, your email address, your exam and subjects, and your practice results.",
  },
];

export function Questions({ prices }: { prices: Prices }) {
  return (
    <section id="questions" aria-labelledby="questions-heading" className={`bg-white ${BAND}`}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <SectionTitle id="questions-heading">Things students ask.</SectionTitle>
        <ul className="grid gap-3 md:grid-cols-2">
          {questions(prices).map((item) => (
            <li key={item.q} className="flex flex-col gap-1.5 rounded-hero bg-ground p-5">
              <h3 className="font-display text-base leading-snug font-bold">{item.q}</h3>
              <p className="text-sm leading-normal text-muted">{item.a}</p>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

export function ClosingCall({ tryHref }: { tryHref: string }) {
  return (
    <section aria-labelledby="closing-heading" className="bg-orange py-16 lg:py-28">
      <div className={`${WRAP} flex flex-col items-center gap-5 text-center`}>
        <Mark size="size-12" />
        <h2 id="closing-heading" className="max-w-[9.5em] font-display text-[2.5rem] leading-[1] font-bold tracking-[-0.03em] lg:text-[5rem]">
          Your first set is waiting.
        </h2>
        <p className="text-base text-ink-soft lg:text-lg">It is free, and it takes about six minutes.</p>
        <StartButton href={tryHref} className="mt-1 sm:w-[22rem]" />
      </div>
    </section>
  );
}
