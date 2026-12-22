"use client";

import { unwrap, type Exam, type Topic } from "@/lib/api/client";
import { examForTopics, mergeSubjects, type AdminSubject } from "@/lib/admin/catalogue";
import { api } from "@/lib/session";
import { useLoad, type Loadable } from "./ui";

export type Catalogue = { exams: Exam[]; subjects: AdminSubject[] };

let cached: Promise<Catalogue> | undefined;

async function loadCatalogue(): Promise<Catalogue> {
  const exams = (await unwrap(api.GET("/v1/exams"))).data;
  const perExam = await Promise.all(
    exams.map(async (exam) => ({
      examCode: exam.code,
      subjects: (await unwrap(api.GET("/v1/exams/{examCode}/subjects", { params: { path: { examCode: exam.code } } }))).data,
    })),
  );
  return { exams, subjects: mergeSubjects(perExam) };
}

/** Every exam and every subject, read from the public catalogue once per visit. */
export function useCatalogue(): Loadable<Catalogue> {
  return useLoad("catalogue", () => {
    cached ??= loadCatalogue().catch((err: unknown) => {
      cached = undefined;
      throw err;
    });
    return cached;
  }).state;
}

/** The topics of one subject. */
export function useTopics(subject: AdminSubject | undefined, chosenExam: string): Loadable<Topic[]> {
  const examCode = examForTopics(subject, chosenExam);
  const key = subject && examCode ? `${examCode}/${subject.slug}` : null;
  return useLoad(key, async () => {
    const detail = await unwrap(api.GET("/v1/exams/{examCode}/subjects/{subjectSlug}", { params: { path: { examCode: examCode!, subjectSlug: subject!.slug } } }));
    return detail.topics;
  }).state;
}
