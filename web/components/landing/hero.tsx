import Link from "next/link";
import { Icon } from "@/components/icons";
import { StatusTag } from "./parts";

export function Hero({ tryHref }: { tryHref: string }) {
  return (
    <section aria-labelledby="hero-heading" className="page flex flex-col gap-3 lg:flex-row lg:gap-4">
      <div className="flex flex-col gap-3 rounded-[1.75rem] bg-lavender p-5 lg:flex-[2] lg:justify-center lg:gap-4 lg:rounded-[2rem] lg:p-10">
        <h1 id="hero-heading" className="font-display text-3xl leading-[1.15] font-bold lg:text-[2.75rem]">
          Pass JAMB and WAEC with practice that fits your phone
        </h1>
        <p className="text-15 leading-normal text-ink-soft lg:max-w-[32.5rem] lg:text-17">
          Past questions, timed mock exams and worked answers. Built to load fast on slow data and to work without it.
        </p>
        <div className="mt-1 flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:gap-2.5">
          <Link href={tryHref} prefetch={false} className="btn-primary">
            Try a free practice set
          </Link>
          <a href="#how-it-works" className="btn-secondary">
            See how it works
          </a>
        </div>
        <p className="text-13 leading-normal text-ink-soft">
          No sign-up needed for your first set. Ready today: practice by topic with worked answers, and timed mock exams. Past papers and offline practice are on the way.
        </p>
      </div>

      <div className="flex flex-col gap-3 lg:flex-1">
        <div className="flex items-center justify-between gap-3 rounded-hero bg-orange p-5">
          <div className="flex flex-col gap-1.5">
            <StatusTag tone="onColour">Example</StatusTag>
            <p className="text-13 font-semibold text-ink-soft">JAMB mock score</p>
            <p className="font-display text-[2.5rem] leading-none font-bold">
              248 <span className="font-sans text-base font-semibold text-ink-soft">/ 400</span>
            </p>
          </div>
          <Icon name="clock" size={36} />
        </div>

        <div className="flex flex-col gap-2.5 rounded-hero bg-white p-5">
          <span className="badge self-start">Sample question</span>
          <p className="text-17 font-medium">
            Simplify 2<sup>3</sup> × 2<sup>4</sup>
          </p>
          <ul className="flex flex-col gap-2">
            <li className="flex min-h-12 items-center gap-3 rounded-row border-2 border-correct bg-correct-tint px-4 py-1.5">
              <span className="w-4 font-bold text-correct">A</span>
              <span className="flex-1">
                2<sup>7</sup>
              </span>
              <span className="flex items-center gap-1 text-13 font-semibold text-correct">
                <Icon name="check" size={18} strokeWidth={2.5} />
                Correct
              </span>
            </li>
            <li className="flex min-h-12 items-center gap-3 rounded-row border border-border px-4 py-1.5">
              <span className="w-4 font-bold">B</span>
              <span className="flex-1">
                2<sup>12</sup>
              </span>
            </li>
          </ul>
        </div>

        <div className="grid grid-cols-2 gap-3">
          <div className="flex flex-col gap-2 rounded-hero bg-sky p-4">
            <Icon name="download" />
            <p className="text-sm font-semibold">Offline sets</p>
            <StatusTag tone="onColour">Coming later</StatusTag>
          </div>
          <div className="flex flex-col gap-2 rounded-hero bg-pink p-4">
            <Icon name="progress" />
            <p className="text-sm font-semibold">Weak topics</p>
          </div>
        </div>
      </div>
    </section>
  );
}
