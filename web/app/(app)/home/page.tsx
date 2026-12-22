"use client";

import Link from "next/link";
import { useSession } from "@/lib/session";
import { tint } from "@/lib/tint";
import { useExamSubjects, useExams } from "@/lib/use-catalogue";

export default function HomePage() {
  const session = useSession();
  const profile = session.status === "ready" ? session.profile : undefined;
  const exams = useExams();
  const subjects = useExamSubjects(profile?.targetExam);
  if (!profile) return null;
  const examName = exams.status === "ready" ? exams.data.find((e) => e.code === profile.targetExam)?.name : undefined;

  return (
    <>
      <header className="flex items-center gap-3">
        <span aria-hidden className="grid size-12 shrink-0 place-items-center rounded-full bg-lilac text-lg font-bold">
          {profile.firstName.charAt(0).toUpperCase()}
        </span>
        <div>
          <h1 className="text-xl font-extrabold leading-tight">Hello, {profile.firstName}</h1>
          <p className="text-sm text-muted">
            {examName ? `Preparing for ${examName}` : "Preparing for your exam"}
            {profile.examYear ? ` ${profile.examYear}` : ""}
          </p>
        </div>
      </header>

      <section className="mt-5 rounded-3xl bg-lilac p-5" aria-labelledby="today-heading">
        <h2 id="today-heading" className="text-3xl font-extrabold leading-none">
          Daily practice
        </h2>
        <p className="mt-2 text-sm font-medium">Ten questions a day keeps your weak topics moving.</p>
        <Link href="/practice" className="btn-primary mt-4">
          Start practising
        </Link>
      </section>

      <section className="mt-6" aria-labelledby="subjects-heading">
        <h2 id="subjects-heading" className="text-xl font-extrabold">
          Your subjects
        </h2>
        {subjects.status === "loading" ? <p className="mt-2 text-muted" role="status">Loading subjects…</p> : null}
        {subjects.status === "error" ? <p className="mt-2 text-danger" role="alert">{subjects.message}</p> : null}
        {subjects.status === "ready" ? (
          <ul className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3" data-testid="subject-list">
            {subjects.data.map((s, i) => (
              <li key={s.id}>
                <Link
                  href={`/exams/${profile.targetExam}/${s.slug}`}
                  className={`flex min-h-28 flex-col justify-between rounded-3xl p-4 ${tint(i)}`}
                >
                  <span className="self-start rounded-full bg-white/60 px-2.5 py-0.5 text-xs font-semibold">
                    {s.publishedQuestions} questions
                  </span>
                  <span className="mt-3 text-base font-bold leading-tight">{s.name}</span>
                </Link>
              </li>
            ))}
          </ul>
        ) : null}
      </section>
    </>
  );
}
