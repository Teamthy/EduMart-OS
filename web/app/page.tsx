import Link from "next/link";
import { Icon, type IconName } from "@/components/icons";
import { SiteFooter, SiteHeader } from "@/components/site-header";
import { listExams } from "@/lib/api/server";

export const dynamic = "force-dynamic";

const EXAM_BLURB: Record<string, string> = {
  utme: "Four subjects, 180 questions, two hours. Practise on a screen that works like the real CBT.",
  wassce: "Objective papers for every subject, with theory questions and model answers to mark yourself.",
};

const FEATURES: { title: string; text: string; icon: IconName; phone: string; desktop: string }[] = [
  { title: "Light on data", text: "Pages are small and load on a slow connection.", icon: "download", phone: "bg-orange", desktop: "lg:bg-orange" },
  { title: "Every subject", text: "All JAMB and WAEC subjects, with the number of questions shown openly.", icon: "book", phone: "bg-sky", desktop: "lg:bg-sky" },
  { title: "Your progress follows you", text: "Sign in on any phone and carry on where you stopped.", icon: "progress", phone: "bg-pink", desktop: "lg:bg-pink" },
];

export default async function LandingPage() {
  const exams = await listExams();
  return (
    <>
      <SiteHeader />
      <main id="main" className="page flex flex-col gap-6 pt-3 lg:gap-7 lg:pt-5">
        <div className="flex flex-col gap-6 lg:flex-row lg:gap-4">
          <section className="flex flex-col gap-2 rounded-hero bg-lavender p-4.5 lg:flex-[2] lg:justify-center lg:gap-4 lg:rounded-[2rem] lg:p-10">
            <h1 className="font-display text-3xl leading-tight font-bold lg:text-[2.75rem]">Practise for JAMB and WAEC, and know what to study next.</h1>
            <p className="text-sm leading-normal text-ink-soft lg:max-w-[32.5rem] lg:text-17">
              Every answer explained. Mock exams timed like the real thing. A list of your weakest topics after every attempt.
            </p>
            <div className="mt-2 flex flex-col gap-2 lg:flex-row lg:flex-wrap lg:gap-2.5">
              <Link href="/sign-up" className="btn-primary">
                Create a free account
              </Link>
              <Link href="/sign-in" className="btn-secondary">
                I already have an account
              </Link>
            </div>
          </section>

          <section className="flex flex-col gap-3 lg:flex-1" aria-labelledby="exams-heading">
            <h2 id="exams-heading" className="title-section">
              Choose your exam
            </h2>
            <ul className="flex flex-1 flex-col gap-2.5 lg:gap-3">
              {exams.map((exam) => (
                <li key={exam.code} className="flex flex-1">
                  <Link href={`/exams/${exam.code}`} className="flex min-h-18 flex-1 items-center justify-between gap-3 rounded-[1.25rem] bg-white px-4.5 py-3.5 text-ink active:bg-lavender-tint lg:rounded-hero lg:p-5">
                    <span className="flex flex-col gap-0.5">
                      <span className="text-base font-semibold lg:font-display lg:text-lg lg:font-bold">{exam.name}</span>
                      <span className="text-13 text-ink-mid">{EXAM_BLURB[exam.code] ?? exam.body}</span>
                      <span className="mt-1 text-13 font-semibold text-violet">See subjects</span>
                    </span>
                    <Icon name="chevron" size={18} className="text-muted" />
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        </div>

        <section aria-labelledby="why-heading" className="flex flex-col gap-3.5">
          <h2 id="why-heading" className="title-section">
            Made for your phone and your data
          </h2>
          <ul className="flex flex-col gap-3.5 lg:flex-row lg:gap-4">
            {FEATURES.map((f) => (
              <li key={f.title} className={`flex items-center gap-3 lg:flex-1 lg:flex-col lg:items-start lg:gap-2 lg:rounded-hero lg:p-5.5 ${f.desktop}`}>
                <span className={`grid size-10 shrink-0 place-items-center rounded-[0.875rem] lg:size-auto lg:bg-transparent ${f.phone}`}>
                  <Icon name={f.icon} />
                </span>
                <span className="flex flex-col gap-0.5 lg:gap-2">
                  <span className="text-15 font-semibold lg:font-display lg:text-lg lg:font-bold">{f.title}</span>
                  <span className="text-13 leading-snug text-muted lg:text-sm lg:text-ink-soft">{f.text}</span>
                </span>
              </li>
            ))}
          </ul>
        </section>
      </main>
      <SiteFooter />
    </>
  );
}
