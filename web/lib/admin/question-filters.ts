import type { QuestionStatus } from "./types";

export type QuestionFilters = { status: QuestionStatus | ""; subject: string; exam: string; year: string; mine: boolean; q: string };

export const NO_FILTERS: QuestionFilters = { status: "", subject: "", exam: "", year: "", mine: false, q: "" };

const STATUSES: QuestionStatus[] = ["draft", "in_review", "published", "retired"];

/** Reads the filters from the page's address, ignoring anything it does not understand. */
export function filtersFromSearch(search: URLSearchParams): QuestionFilters {
  const status = search.get("status") ?? "";
  return {
    status: (STATUSES as string[]).includes(status) ? (status as QuestionStatus) : "",
    subject: search.get("subject") ?? "",
    exam: search.get("exam") ?? "",
    year: search.get("year") ?? "",
    mine: search.get("mine") === "1",
    q: search.get("q") ?? "",
  };
}

/** The address that shows these filters, so a filtered list can be linked to and returned to. */
export function filtersToSearch(f: QuestionFilters): string {
  const p = new URLSearchParams();
  if (f.status) p.set("status", f.status);
  if (f.subject) p.set("subject", f.subject);
  if (f.exam) p.set("exam", f.exam);
  if (f.year.trim()) p.set("year", f.year.trim());
  if (f.mine) p.set("mine", "1");
  if (f.q.trim()) p.set("q", f.q.trim());
  const s = p.toString();
  return s ? `?${s}` : "";
}

export type QuestionQuery = { status?: QuestionStatus; subjectSlug?: string; examCode?: string; year?: number; mine?: boolean; q?: string };

/**
 * The query the API is sent. A year that is not yet a year and a search of one letter are left
 * out rather than sent to be refused, so the list keeps working while someone is typing.
 */
export function filtersToQuery(f: QuestionFilters): QuestionQuery {
  const query: QuestionQuery = {};
  if (f.status) query.status = f.status;
  if (f.subject) query.subjectSlug = f.subject;
  if (f.exam) query.examCode = f.exam;
  const year = Number(f.year);
  if (f.year.trim() && Number.isInteger(year) && year >= 1970 && year <= 2100) query.year = year;
  if (f.mine) query.mine = true;
  const q = f.q.trim().slice(0, 200);
  if (q.length >= 2) query.q = q;
  return query;
}

/** The most questions one bulk request may carry. */
export const BULK_LIMIT = 200;
