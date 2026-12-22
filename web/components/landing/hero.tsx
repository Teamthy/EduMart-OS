import { Icon } from "@/components/icons";
import { StartButton, WRAP } from "./parts";

// Question tiles of the drawing: the colour of each answered one, in order. Tile 8 is the open question.
const DONE: Record<number, string> = {
  1: "bg-lavender",
  2: "bg-orange",
  3: "bg-mint",
  4: "bg-sky",
  6: "bg-notice-tint",
  7: "bg-lavender",
  9: "bg-mint",
  11: "bg-pink",
  12: "bg-notice-tint",
};
const CURRENT = 8;

const TILE = "grid aspect-square place-items-center rounded-[28%] text-sm font-semibold lg:text-base";

/** A drawing of a question grid. Nothing in it can be pressed. */
function QuestionGrid() {
  return (
    <div
      role="img"
      aria-label="Drawing of a question grid numbered 1 to 20: nine questions are answered and question 8 is open."
      className="grid w-full max-w-[30rem] grid-cols-5 gap-2 rounded-[2rem] bg-white p-4 sm:gap-3 sm:p-6 lg:p-7"
    >
      {Array.from({ length: 20 }, (_, i) => i + 1).map((n) =>
        n === CURRENT ? (
          <span key={n} className={`${TILE} bg-ink font-bold text-white`}>
            {n}
          </span>
        ) : DONE[n] ? (
          <span key={n} className={`${TILE} ${DONE[n]} text-ink`}>
            <Icon name="check" size={18} strokeWidth={3} />
          </span>
        ) : (
          <span key={n} className={`${TILE} border border-line text-muted`}>
            {n}
          </span>
        ),
      )}
    </div>
  );
}

export function Hero({ tryHref }: { tryHref: string }) {
  return (
    <section aria-labelledby="hero-heading" className="bg-lavender">
      <div className={`${WRAP} flex flex-col gap-10 pt-8 pb-12 lg:flex-row lg:items-center lg:justify-between lg:gap-12 lg:pt-14 lg:pb-24`}>
        <div className="flex flex-col gap-5 lg:gap-7">
          <h1 id="hero-heading" className="max-w-[9.5em] font-display text-[2.75rem] leading-[1] font-bold tracking-[-0.03em] sm:text-6xl lg:text-[6rem]">
            Practise today. Walk in ready.
          </h1>
          <p className="max-w-[30rem] text-17 leading-normal text-ink-soft lg:text-xl">Past questions, mock exams and worked answers for JAMB and WAEC.</p>
          <div className="flex flex-col gap-2.5 sm:w-fit">
            <StartButton href={tryHref} />
            <p className="text-center text-13 font-medium text-ink">Free to start · Built for slow data · Works on low-end phones</p>
          </div>
        </div>
        <div className="flex justify-center lg:w-[30rem] lg:shrink-0">
          <QuestionGrid />
        </div>
      </div>
    </section>
  );
}
