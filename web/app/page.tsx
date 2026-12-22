import Link from "next/link";
import { SiteFooter, SiteHeader } from "@/components/site-header";
import { listExams } from "@/lib/api/server";
import { tint } from "@/lib/tint";

export const dynamic = "force-dynamic";

const EXAM_BLURB: Record<string, string> = {
  utme: "Four subjects, 180 questions, two hours. Practise on a screen that works like the real CBT.",
  wassce: "Objective papers for every subject, with theory questions and model answers to mark yourself.",
};

export default async function LandingPage() {
  const exams = await listExams();
  return (
    <>
      <SiteHeader />
      <main id="main">
        <section className="page pt-4">
          <div className="rounded-3xl bg-lilac p-6">
            <h1 className="text-3xl font-extrabold leading-tight">Practise for JAMB and WAEC, and know what to study next.</h1>
            <p className="mt-3 text-lg">
              Every answer explained. Mock exams timed like the real thing. A list of your weakest topics after every attempt.
            </p>
            <div className="mt-5 flex flex-col gap-3 sm:flex-row">
              <Link href="/sign-up" className="btn-primary">
                Create a free account
              </Link>
              <Link href="/sign-in" className="btn-secondary">
                I already have an account
              </Link>
            </div>
          </div>
        </section>

        <section className="page mt-8" aria-labelledby="exams-heading">
          <h2 id="exams-heading" className="text-xl font-bold">
            Choose your exam
          </h2>
          <ul className="mt-3 grid gap-3 sm:grid-cols-2">
            {exams.map((exam, i) => (
              <li key={exam.code}>
                <Link href={`/exams/${exam.code}`} className={`block rounded-3xl p-5 ${tint(i)}`}>
                  <span className="block text-xl font-extrabold">{exam.name}</span>
                  <span className="mt-1 block text-sm">{EXAM_BLURB[exam.code] ?? exam.body}</span>
                  <span className="mt-3 block font-semibold underline">See subjects</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>

        <section className="page mt-8" aria-labelledby="why-heading">
          <h2 id="why-heading" className="text-xl font-bold">
            Made for your phone and your data
          </h2>
          <ul className="mt-3 space-y-2">
            {[
              ["Light on data", "Pages are small and load on a slow connection."],
              ["Every subject", "All JAMB and WAEC subjects, with the number of questions shown openly."],
              ["Your progress follows you", "Sign in on any phone and carry on where you stopped."],
            ].map(([title, text]) => (
              <li key={title} className="card">
                <span className="block font-bold">{title}</span>
                <span className="block text-sm text-muted">{text}</span>
              </li>
            ))}
          </ul>
        </section>
      </main>
      <SiteFooter />
    </>
  );
}
