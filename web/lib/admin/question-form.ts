import type { AdminQuestion, AdminQuestionInput, OptionLabel } from "./types";

export const OPTION_LABELS: OptionLabel[] = ["A", "B", "C", "D", "E"];

/** The editor's state. Everything is a string so each input can hold whatever was typed. */
export type QuestionForm = {
  subjectSlug: string;
  topicId: string;
  examCode: string;
  year: string;
  difficulty: string;
  stem: string;
  options: Record<OptionLabel, string>;
  correct: OptionLabel | "";
  /** An option's own language or direction, where the question has one. Kept, not edited here. */
  optionMeta: Partial<Record<OptionLabel, { lang?: string; dir?: "ltr" | "rtl" }>>;
  explanation: string;
  source: string;
  licence: string;
  lang: string;
  dir: "ltr" | "rtl";
  passageId: string;
};

export type FormField = "subjectSlug" | "topicId" | "examCode" | "year" | "difficulty" | "stem" | "options" | "explanation" | "source" | "licence" | "lang" | "dir";

/** The order of the fields on the page, used to find the first one with an error. */
export const FIELD_ORDER: FormField[] = ["subjectSlug", "topicId", "examCode", "year", "difficulty", "lang", "dir", "stem", "options", "explanation", "source", "licence"];

export type FieldErrors = Partial<Record<FormField, string[]>>;

export function emptyForm(): QuestionForm {
  return {
    subjectSlug: "",
    topicId: "",
    examCode: "",
    year: "",
    difficulty: "2",
    stem: "",
    options: { A: "", B: "", C: "", D: "", E: "" },
    correct: "",
    optionMeta: {},
    explanation: "",
    source: "",
    licence: "",
    lang: "en",
    dir: "ltr",
    passageId: "",
  };
}

export function formFromQuestion(q: AdminQuestion): QuestionForm {
  const form = emptyForm();
  for (const o of q.options) {
    form.options[o.label] = o.body;
    if (o.isCorrect) form.correct = o.label;
    if (o.lang || o.dir) form.optionMeta[o.label] = { ...(o.lang ? { lang: o.lang } : {}), ...(o.dir ? { dir: o.dir } : {}) };
  }
  return {
    ...form,
    subjectSlug: q.subjectSlug,
    topicId: q.topicId ?? "",
    examCode: q.examCode ?? "",
    year: q.year === undefined ? "" : String(q.year),
    difficulty: String(q.difficulty),
    stem: q.stem,
    explanation: q.explanation,
    source: q.source,
    licence: q.licence,
    lang: q.lang,
    dir: q.dir,
    passageId: q.passage?.id ?? "",
  };
}

/** The options that have text, in order. An empty box is simply not an option. */
export function filledOptions(form: QuestionForm): AdminQuestionInput["options"] {
  return OPTION_LABELS.filter((l) => form.options[l].trim() !== "").map((label) => ({
    label,
    body: form.options[label].trim(),
    ...form.optionMeta[label],
    isCorrect: form.correct === label,
  }));
}

/** What the API is sent. Text is trimmed at both ends and otherwise left exactly as typed. */
export function formToInput(form: QuestionForm): AdminQuestionInput {
  const input: AdminQuestionInput = {
    subjectSlug: form.subjectSlug,
    type: "objective",
    stem: form.stem.trim(),
    lang: form.lang.trim(),
    dir: form.dir,
    difficulty: Number(form.difficulty),
    explanation: form.explanation.trim(),
    source: form.source.trim(),
    licence: form.licence.trim(),
    options: filledOptions(form),
  };
  if (form.topicId) input.topicId = form.topicId;
  if (form.examCode) input.examCode = form.examCode;
  if (form.year.trim()) input.year = Number(form.year);
  if (form.passageId) input.passageId = form.passageId;
  return input;
}

const LANG = /^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$/;

function add(errors: FieldErrors, field: FormField, message: string) {
  (errors[field] ??= []).push(message);
}

/**
 * Checks that cannot wait for the API: what its contract refuses outright before any rule is
 * looked at (an empty question, a year that is not a year). Whether a question is complete
 * enough to review, and everything about who may do what, is the API's to say.
 */
export function checkForm(form: QuestionForm): FieldErrors {
  const errors: FieldErrors = {};
  if (!form.subjectSlug) add(errors, "subjectSlug", "Choose a subject.");
  if (form.year.trim()) {
    const year = Number(form.year);
    if (!Number.isInteger(year) || year < 1970 || year > 2100) add(errors, "year", "Enter a year from 1970 to 2100, or leave it empty.");
  }
  if (!["1", "2", "3"].includes(form.difficulty)) add(errors, "difficulty", "Choose a difficulty.");
  if (!LANG.test(form.lang.trim())) add(errors, "lang", "Enter a language code such as en, yo, ig, ha or ar.");
  if (!form.stem.trim()) add(errors, "stem", "Write the question.");
  else if (form.stem.length > 20000) add(errors, "stem", "The question is too long (20,000 characters at most).");
  const gap = OPTION_LABELS.find((l, i) => form.options[l].trim() !== "" && OPTION_LABELS.slice(0, i).some((p) => form.options[p].trim() === ""));
  if (gap) add(errors, "options", `Do not leave a gap: fill in the options before ${gap}.`);
  if (OPTION_LABELS.some((l) => form.options[l].length > 4000)) add(errors, "options", "An option is too long (4,000 characters at most).");
  if (form.correct && form.options[form.correct].trim() === "") add(errors, "options", `Option ${form.correct} is marked correct but is empty.`);
  if (form.explanation.length > 20000) add(errors, "explanation", "The explanation is too long (20,000 characters at most).");
  if (!form.source.trim()) add(errors, "source", "Say where the question comes from.");
  else if (form.source.length > 500) add(errors, "source", "The source is too long (500 characters at most).");
  if (!form.licence.trim()) add(errors, "licence", "Say what right we have to use it.");
  else if (form.licence.length > 500) add(errors, "licence", "The licence is too long (500 characters at most).");
  return errors;
}

const API_FIELDS: Record<string, FormField> = {
  subjectSlug: "subjectSlug",
  topicId: "topicId",
  examCode: "examCode",
  year: "year",
  difficulty: "difficulty",
  stem: "stem",
  options: "options",
  explanation: "explanation",
  source: "source",
  licence: "licence",
  lang: "lang",
  dir: "dir",
};

/**
 * Sorts the API's field messages under the editor's fields. A field the editor does not show
 * (the API may name one such as `type` or `options[1].body`) is matched by its first part, and
 * what still cannot be placed is returned separately so it is never lost.
 */
export function placeProblems(problems: readonly { field: string; message: string }[]): { fields: FieldErrors; other: string[] } {
  const fields: FieldErrors = {};
  const other: string[] = [];
  for (const p of problems) {
    const key = API_FIELDS[p.field] ?? API_FIELDS[p.field.split(/[.[/]/)[0] ?? ""];
    if (key) add(fields, key, p.message);
    else other.push(p.message);
  }
  return { fields, other };
}

export function firstErrorField(errors: FieldErrors): FormField | undefined {
  return FIELD_ORDER.find((f) => (errors[f]?.length ?? 0) > 0);
}

export function hasErrors(errors: FieldErrors): boolean {
  return firstErrorField(errors) !== undefined;
}

export function sameForm(a: QuestionForm, b: QuestionForm): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}
