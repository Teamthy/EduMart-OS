"use client";

import Link from "next/link";
import { useSession } from "@/lib/session";
import { SubjectRow } from "@/components/subject-row";
import { useExamSubjects, useExams } from "@/lib/use-catalogue";

export default function HomePage() {
  const session = useSession();
  const profile = session.status === "ready" ? session.profile : undefined;
  const exams = useExams();
  const subjects = useExamSubjects(profile?.targetExam);
  if (!profile) return null;
  const examName = exams.status === "ready" ? exams.data.find((e) => e.code === profile.targetExam)?.name : undefined;

  return (
    <div className="flex flex-col gap-3.5 lg:gap-5">
      <header className="flex items-center gap-3 lg:pt-2">
        <span aria-hidden className="grid size-12 shrink-0 place-items-center rounded-full bg-orange font-display text-xl font-bold lg:hidden">
          {profile.firstName.charAt(0).toUpperCase()}
        </span>
        <div className="flex min-w-0 flex-col gap-0.5 lg:gap-1">
          <h1 className="font-display text-xl leading-tight font-bold lg:text-3xl">Hello, {profile.firstName}</h1>
          <p className="text-13 text-muted lg:text-sm">
            {examName ? `Preparing for ${examName}` : "Preparing for your exam"}
            {profile.examYear ? ` ${profile.examYear}` : ""}
          </p>
        </div>
      </header>

      <section className="flex flex-col gap-2 rounded-hero bg-lavender p-4.5 lg:gap-2.5 lg:rounded-[1.75rem] lg:p-7" aria-labelledby="today-heading">
        <h2 id="today-heading" className="font-display text-26 leading-[1.15] font-bold lg:text-[2rem]">
          Daily practice
        </h2>
        <p className="text-13 text-ink-soft lg:text-sm">Ten questions a day keeps your weak topics moving.</p>
        <div className="mt-1.5 flex lg:mt-2">
          <Link href="/practice" className="btn-primary btn-sm">
            Start practising
          </Link>
        </div>
      </section>

      <section className="mt-1.5" aria-labelledby="subjects-heading">
        <h2 id="subjects-heading" className="title-section">
          Your subjects
        </h2>
        {subjects.status === "loading" ? <p className="mt-2 text-muted" role="status">Loading subjects…</p> : null}
        {subjects.status === "error" ? <p className="alert-error mt-2" role="alert">{subjects.message}</p> : null}
        {subjects.status === "ready" ? (
          <ul className="mt-2.5 grid gap-2 sm:grid-cols-2 xl:grid-cols-3" data-testid="subject-list">
            {subjects.data.map((s, i) => (
              <li key={s.id}>
                <SubjectRow href={`/practice?subject=${s.slug}`} name={s.name} detail={`${s.publishedQuestions} questions`} index={i} />
              </li>
            ))}
          </ul>
        ) : null}
      </section>
    </div>
  );
}
