"use client";

import Link from "next/link";
import { Icon } from "@/components/icons";
import { NextStepCard } from "@/components/next-step-card";
import { StreakStrip } from "@/components/streak-strip";
import { SubjectRow } from "@/components/subject-row";
import { formatScore } from "@/lib/format";
import { percent } from "@/lib/progress";
import { useSession } from "@/lib/session";
import { useExamSubjects, useExams } from "@/lib/use-catalogue";
import { useProgress } from "@/lib/use-progress";

export default function HomePage() {
  const session = useSession();
  const profile = session.status === "ready" ? session.profile : undefined;
  const exams = useExams();
  const subjects = useExamSubjects(profile?.targetExam);
  const progress = useProgress();
  if (!profile) return null;
  const examName = exams.status === "ready" ? exams.data.find((e) => e.code === profile.targetExam)?.name : undefined;
  const data = progress.status === "ready" ? progress.data : undefined;
  const lastMock = data?.recentMocks[0];
  const accuracy = data ? percent(data.totals.correctAnswers, data.totals.questionsAnswered) : null;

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

      {data ? <NextStepCard progress={data} /> : null}
      {progress.status === "loading" ? (
        // These hold the places of the next step, the week and the two tiles, so the page does not
        // jump, and offer nothing to tap that is about to change.
        <>
          <div className="min-h-56 rounded-hero bg-lavender min-[400px]:min-h-45 lg:min-h-53 lg:rounded-[1.75rem]" role="status" aria-label="Loading your next step" />
          <div aria-hidden className="min-h-51 lg:min-h-25" />
        </>
      ) : null}
      {progress.status === "error" ? (
        // The suggestion could not be loaded. Practice never waits on it.
        <section className="flex flex-col gap-2 rounded-hero bg-lavender p-4.5 lg:gap-2.5 lg:rounded-[1.75rem] lg:p-7" aria-labelledby="today-heading">
          <h2 id="today-heading" className="font-display text-26 leading-[1.15] font-bold lg:text-[2rem]">
            Daily practice
          </h2>
          <p className="text-13 text-ink-soft lg:text-sm">Ten questions a day keeps your weak topics moving.</p>
          <div className="mt-1.5 flex lg:mt-2">
            <Link href="/practice" className="btn-primary btn-sm">
              Start practice
            </Link>
          </div>
        </section>
      ) : null}

      {data ? (
        <div className="flex flex-col gap-3.5 lg:grid lg:grid-cols-2 lg:items-start lg:gap-5">
          <StreakStrip streak={data.streak} activity={data.activity} />
          <div className="grid grid-cols-2 gap-2.5">
            <Tile href="/mocks" colour="bg-orange" icon="clock" title="Mock exam" detail={lastMock ? `Last score ${formatScore(lastMock.score)} / ${formatScore(lastMock.maxScore)}` : "Not taken yet"} />
            <Tile href="/progress" colour="bg-mint" icon="progress" title="Progress" detail={accuracy === null ? "Nothing yet" : `${accuracy}% accuracy`} />
          </div>
        </div>
      ) : null}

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

function Tile({ href, colour, icon, title, detail }: { href: string; colour: string; icon: "clock" | "progress"; title: string; detail: string }) {
  return (
    <Link href={href} className={`flex min-h-25 flex-col justify-between rounded-[1.375rem] p-3.5 text-ink ${colour}`}>
      <Icon name={icon} size={22} />
      <span className="flex flex-col gap-0.5">
        <span className="font-display text-base font-bold">{title}</span>
        <span className="text-xs text-ink-soft">{detail}</span>
      </span>
    </Link>
  );
}
