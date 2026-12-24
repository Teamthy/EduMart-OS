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
  // An answer cached from before the API listed years has none: treat that as an empty list.
  const years = (data as Partial<typeof data>).years ?? [];
  return (
    <>
      <SiteHeader />
      <main id="main" className="page pt-2 pb-6">
        <nav aria-label="Breadcrumb" className="text-13 text-muted">
          <Link href="/" className="inline-flex min-h-11 items-center font-semibold text-violet">
            Home
          </Link>{" "}
          /{" "}
          <Link href={`/exams/${data.exam.code}`} className="inline-flex min-h-11 items-center font-semibold text-violet">
            {data.exam.name}
          </Link>{" "}
          / {data.subject.name}
        </nav>
        <div className="lg:grid lg:grid-cols-[3fr_2fr] lg:items-start lg:gap-x-6">
          <div>
            <h1 className="title-page">
              {data.exam.name} {data.subject.name}
            </h1>
            <p className="mt-1 text-sm text-muted">{data.subject.publishedQuestions} questions available.</p>

            <section className="mt-5" aria-labelledby="topics-heading">
              <h2 id="topics-heading" className="title-section">
                Topics
              </h2>
              <ul className="mt-2.5 space-y-2">
                {data.topics.map((t) => (
                  <li key={t.id} className="row justify-between">
                    <span className="text-15 font-semibold">{t.name}</span>
                    <span className="shrink-0 text-xs font-bold text-muted">{t.publishedQuestions} questions</span>
                  </li>
                ))}
              </ul>
            </section>

            {years.length > 0 ? (
              <section className="mt-5" aria-labelledby="years-heading">
                <h2 id="years-heading" className="title-section">
                  Past questions by year
                </h2>
                <ul className="mt-2.5 flex flex-wrap gap-2" data-testid="years">
                  {years.map((y) => (
                    <li key={y.year} className="rounded-full bg-white px-3.5 py-2 text-sm font-semibold">
                      {y.year} <span className="text-xs font-bold text-muted">· {y.publishedQuestions}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ) : null}
          </div>

          <div className="mt-5 flex flex-col gap-4 lg:sticky lg:top-6 lg:mt-0">
            {format ? (
              <section className="card" aria-labelledby="format-heading">
                <h2 id="format-heading" className="font-display text-15 font-bold">
                  Exam format
                </h2>
                <p className="mt-1.5 text-sm leading-relaxed text-ink-soft">
                  {format.questionCount} questions.{" "}
                  {format.durationScope === "sitting"
                    ? `${formatDuration(format.durationSeconds)} for the whole exam, shared across all four subjects.`
                    : `${formatDuration(format.durationSeconds)} for this paper.`}
                </p>
                {!format.verified ? (
                  <p className="mt-1.5 text-xs text-muted">This format has not yet been checked against the exam body&apos;s latest guide.</p>
                ) : null}
              </section>
            ) : null}

            <div className="rounded-hero bg-lavender p-4.5">
              <Link href={`/try/${data.exam.code}/${data.subject.slug}`} prefetch={false} className="btn-primary w-full">
                Try 10 questions free
              </Link>
              <p className="mt-2 text-center text-13 text-ink-soft">No account needed for your first set.</p>
            </div>
          </div>
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
