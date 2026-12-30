import "server-only";
import { serverApiUrl } from "@/lib/config";
import { ApiError, createApi, unwrap, type Exam, type ExamSubject, type ExamSubjectDetail, type Pricing } from "./client";

// Public catalogue pages are rendered on the server and cached briefly, so a student on a slow
// connection receives finished HTML and search engines can index it.
const REVALIDATE_SECONDS = 300;

function api() {
  return createApi(serverApiUrl(), undefined, (input, init) =>
    fetch(input, { ...init, next: { revalidate: REVALIDATE_SECONDS } }),
  );
}

export async function listExams(): Promise<Exam[]> {
  return (await unwrap(api().GET("/v1/exams"))).data;
}

export async function listExamSubjects(examCode: string): Promise<ExamSubject[] | null> {
  return orNull(async () => (await unwrap(api().GET("/v1/exams/{examCode}/subjects", { params: { path: { examCode } } }))).data);
}

export async function getExamSubject(examCode: string, subjectSlug: string): Promise<ExamSubjectDetail | null> {
  return orNull(() =>
    unwrap(api().GET("/v1/exams/{examCode}/subjects/{subjectSlug}", { params: { path: { examCode, subjectSlug } } })),
  );
}

export async function getPricing(): Promise<Pricing> {
  return unwrap(api().GET("/v1/pricing"));
}

// "Not found" and "not a valid address" both mean the page does not exist.
async function orNull<T>(fn: () => Promise<T>): Promise<T | null> {
  try {
    return await fn();
  } catch (err) {
    if (err instanceof ApiError && (err.code === "not_found" || err.code === "validation_failed")) return null;
    throw err;
  }
}
