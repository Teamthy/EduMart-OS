import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { SiteFooter, SiteHeader } from "@/components/site-header";
import { getExamSubject } from "@/lib/api/server";
import { formatDuration } from "@/lib/format";

export const dynamic = "force-dynamic";

type Props = { params: Promise<{ exam: string; subject: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { exam, subject } = await params;
  const data = await getExamSubject(exam, subject);
  if (!data) return { title: "Subject not found" };
  return {
    title: `${data.exam.name} ${data.subject.name} practice questions`,
    description: `Practise ${data.exam.name} ${data.subject.name} by topic: ${data.topics
      .slice(0, 4)
      .map((t) => t.name)
      .join(", ")}.`,
    alternates: { canonical: `/exams/${data.exam.code}/${data.subject.slug}` },
  };
}

export default async function SubjectPage({ params }: Props) {
  const { exam, subject } = await params;
  const data = await getExamSubject(exam, subject);
  if (!data) notFound();
  const { format } = data;
  return (
    <>
      <SiteHeader />
      <main id="main" className="page py-6">
        <nav aria-label="Breadcrumb" className="text-sm text-muted">
          <Link href="/" className="underline">
            Home
          </Link>{" "}
          /{" "}
          <Link href={`/exams/${data.exam.code}`} className="underline">
            {data.exam.name}
          </Link>{" "}
          / {data.subject.name}
        </nav>
        <h1 className="mt-2 text-2xl font-extrabold">
          {data.exam.name} {data.subject.name}
        </h1>
        <p className="mt-1 text-muted">{data.subject.publishedQuestions} questions available.</p>

        {format ? (
          <section className="card mt-4" aria-labelledby="format-heading">
            <h2 id="format-heading" className="font-bold">
              Exam format
            </h2>
            <p className="mt-1">
              {format.questionCount} questions.{" "}
              {format.durationScope === "sitting"
                ? `${formatDuration(format.durationSeconds)} for the whole exam, shared across all four subjects.`
                : `${formatDuration(format.durationSeconds)} for this paper.`}
            </p>
            {!format.verified ? (
              <p className="mt-1 text-sm text-muted">This format has not yet been checked against the exam body&apos;s latest guide.</p>
            ) : null}
          </section>
        ) : null}

        <section className="mt-6" aria-labelledby="topics-heading">
          <h2 id="topics-heading" className="text-lg font-bold">
            Topics
          </h2>
          <ul className="mt-2 space-y-2">
            {data.topics.map((t) => (
              <li key={t.id} className="card flex min-h-14 items-center justify-between gap-3">
                <span className="font-semibold">{t.name}</span>
                <span className="shrink-0 text-sm text-muted">{t.publishedQuestions} questions</span>
              </li>
            ))}
          </ul>
        </section>

        <div className="mt-6">
          <Link href={`/try/${data.exam.code}/${data.subject.slug}`} prefetch={false} className="btn-primary w-full sm:w-auto">
            Try 10 questions free
          </Link>
          <p className="mt-2 text-sm text-muted">No account needed for your first set.</p>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
