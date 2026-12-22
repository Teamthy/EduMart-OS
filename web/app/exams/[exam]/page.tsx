import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { SiteFooter, SiteHeader } from "@/components/site-header";
import { SubjectList } from "@/components/subject-list";
import { listExamSubjects, listExams } from "@/lib/api/server";

export const dynamic = "force-dynamic";

type Props = { params: Promise<{ exam: string }> };

async function load(examCode: string) {
  const [exams, subjects] = await Promise.all([listExams(), listExamSubjects(examCode)]);
  const exam = exams.find((e) => e.code === examCode);
  return exam && subjects ? { exam, subjects } : null;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const data = await load((await params).exam);
  if (!data) return { title: "Exam not found" };
  return {
    title: `${data.exam.name} subjects`,
    description: `Practice questions for all ${data.subjects.length} ${data.exam.name} subjects, with explained answers.`,
    alternates: { canonical: `/exams/${data.exam.code}` },
  };
}

export default async function ExamPage({ params }: Props) {
  const data = await load((await params).exam);
  if (!data) notFound();
  return (
    <>
      <SiteHeader />
      <main id="main" className="page pt-2 pb-6">
        <nav aria-label="Breadcrumb" className="text-13 text-muted">
          <Link href="/" className="inline-flex min-h-11 items-center font-semibold text-violet">
            Home
          </Link>{" "}
          / {data.exam.name}
        </nav>
        <h1 className="title-page">{data.exam.name} subjects</h1>
        <p className="mt-1 text-sm text-muted">
          {data.subjects.length} subjects. Questions are original samples until the full question bank is loaded.
        </p>
        <div className="mt-6">
          <SubjectList examCode={data.exam.code} subjects={data.subjects} />
        </div>
      </main>
      <SiteFooter />
    </>
  );
}
