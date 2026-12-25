import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Exam = components["schemas"]["Exam"];
export type ExamSubject = components["schemas"]["ExamSubject"];
export type ExamSubjectDetail = components["schemas"]["ExamSubjectDetail"];
export type Topic = components["schemas"]["Topic"];
export type Profile = components["schemas"]["Profile"];
export type ProfileUpdate = components["schemas"]["ProfileUpdate"];
export type PracticeSet = components["schemas"]["PracticeSet"];
export type PracticeSetSummary = components["schemas"]["PracticeSetSummary"];
export type PracticeQuestion = components["schemas"]["PracticeQuestion"];
export type PracticeAnswerResult = components["schemas"]["PracticeAnswerResult"];
export type PracticeOption = components["schemas"]["PracticeOption"];
export type QuestionResult = components["schemas"]["QuestionResult"];
export type Passage = components["schemas"]["Passage"];
export type StudyBank = components["schemas"]["StudyBank"];
export type PracticeSource = components["schemas"]["PracticeSource"];
export type ExamFormat = components["schemas"]["ExamFormat"];
export type TopicScore = components["schemas"]["TopicScore"];
export type MockMode = components["schemas"]["MockMode"];
export type MockPlan = components["schemas"]["MockPlan"];
export type MockExam = components["schemas"]["MockExam"];
export type MockExamSummary = components["schemas"]["MockExamSummary"];
export type MockQuestion = components["schemas"]["MockQuestion"];
export type MockSubject = components["schemas"]["MockSubject"];
export type MockSaveResult = components["schemas"]["MockSaveResult"];
export type Progress = components["schemas"]["Progress"];
export type NextStep = components["schemas"]["NextStep"];
export type SubjectProgress = components["schemas"]["SubjectProgress"];
export type WeakTopic = components["schemas"]["WeakTopic"];
export type MockScore = components["schemas"]["MockScore"];
export type PracticeSetCreate = components["schemas"]["PracticeSetCreate"];
export type QuestionReport = components["schemas"]["QuestionReport"];
export type ReportReason = components["schemas"]["ReportReason"];
export type ReportStatus = components["schemas"]["ReportStatus"];
export type Pricing = components["schemas"]["Pricing"];
export type Wallet = components["schemas"]["Wallet"];
export type WalletEntry = components["schemas"]["WalletEntry"];
export type Payment = components["schemas"]["Payment"];
export type PaymentStatus = components["schemas"]["PaymentStatus"];
export type ErrorBody = components["schemas"]["ErrorResponse"];
export type ErrorCode = ErrorBody["error"]["code"];

/** A failure the user can be told about. `code` is the API's stable error code. */
export class ApiError extends Error {
  readonly code: ErrorCode | "network";
  readonly status: number;
  readonly fields: Record<string, string>;
  /** Every field message in the order sent. A field can have more than one; `fields` keeps the last. */
  readonly problems: { field: string; message: string }[];
  readonly requestId?: string;
  /** With the refusals about points: what the request would cost, what the student holds, and when free questions return. */
  readonly costPoints?: number;
  readonly balancePoints?: number;
  readonly resetsAt?: string;

  constructor(status: number, body: unknown) {
    const parsed = parseErrorBody(body);
    super(parsed?.message ?? fallbackMessage(status));
    this.name = "ApiError";
    this.status = status;
    this.code = parsed?.code ?? (status === 0 ? "network" : "internal");
    this.requestId = parsed?.requestId;
    this.costPoints = parsed?.costPoints;
    this.balancePoints = parsed?.balancePoints;
    this.resetsAt = parsed?.resetsAt;
    this.problems = parsed?.fields ?? [];
    this.fields = Object.fromEntries(this.problems.map((f) => [f.field, f.message]));
  }
}

function parseErrorBody(body: unknown): ErrorBody["error"] | undefined {
  if (typeof body !== "object" || body === null || !("error" in body)) return undefined;
  const err = (body as { error: unknown }).error;
  if (typeof err !== "object" || err === null) return undefined;
  const e = err as Partial<ErrorBody["error"]>;
  if (typeof e.code !== "string" || typeof e.message !== "string") return undefined;
  return e as ErrorBody["error"];
}

function fallbackMessage(status: number): string {
  if (status === 0) return "You appear to be offline. Check your connection and try again.";
  return "Something went wrong. Please try again.";
}

export type TokenSource = () => Promise<string | null>;

/**
 * The typed API client. Every path, parameter and response type comes from openapi.yaml through
 * the generated schema, so a call the API does not offer fails to compile.
 */
export function createApi(baseUrl: string, getToken?: TokenSource, fetchImpl?: typeof fetch, getGuestToken?: () => string | null) {
  const client = createClient<paths>({ baseUrl, fetch: fetchImpl });
  client.use({
    async onRequest({ request }) {
      const token = getToken ? await getToken() : null;
      if (token) {
        request.headers.set("Authorization", `Bearer ${token}`);
        return request;
      }
      // A visitor on the free trial is identified by a guest token instead.
      const guest = getGuestToken?.();
      if (guest) request.headers.set("X-Guest-Token", guest);
      return request;
    },
  });
  return client;
}

/** Unwraps an openapi-fetch result, turning any failure into an ApiError. */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let result;
  try {
    result = await call;
  } catch {
    throw new ApiError(0, undefined);
  }
  if (result.error !== undefined || result.data === undefined) {
    throw new ApiError(result.response.status, result.error);
  }
  return result.data;
}
