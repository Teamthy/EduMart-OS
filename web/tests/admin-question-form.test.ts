import { describe, expect, it } from "vitest";
import { checkForm, emptyForm, firstErrorField, formFromQuestion, formToInput, hasErrors, placeProblems, sameForm, type QuestionForm } from "@/lib/admin/question-form";
import type { AdminQuestion } from "@/lib/admin/types";

const question: AdminQuestion = {
  id: "11111111-1111-4111-8111-111111111111",
  status: "draft",
  type: "objective",
  subjectSlug: "arabic",
  subjectName: "Arabic",
  topicId: "22222222-2222-4222-8222-222222222222",
  topicName: "Grammar",
  examCode: "utme",
  year: 2019,
  stem: "ما هو $x$؟",
  lang: "ar",
  dir: "rtl",
  difficulty: 3,
  explanation: "Because.",
  source: "JAMB UTME 2019",
  licence: "Used with permission",
  isSample: false,
  options: [
    { id: "a", label: "A", body: "واحد", isCorrect: false },
    { id: "b", label: "B", body: "two", lang: "en", dir: "ltr", isCorrect: true },
  ],
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
  revisions: [],
  passage: { id: "33333333-3333-4333-8333-333333333333", title: "T", body: "B", lang: "ar", dir: "rtl" },
};

function complete(): QuestionForm {
  return { ...emptyForm(), subjectSlug: "mathematics", stem: "What is $1+1$?", options: { A: "1", B: "2", C: "", D: "", E: "" }, correct: "B", source: "Written by us", licence: "Original work" };
}

describe("question form", () => {
  it("turns a question into a form and back without losing anything", () => {
    const form = formFromQuestion(question);
    expect(form.options).toEqual({ A: "واحد", B: "two", C: "", D: "", E: "" });
    expect(form.correct).toBe("B");
    expect(form.year).toBe("2019");
    expect(formToInput(form)).toEqual({
      subjectSlug: "arabic",
      topicId: question.topicId,
      examCode: "utme",
      year: 2019,
      type: "objective",
      stem: "ما هو $x$؟",
      lang: "ar",
      dir: "rtl",
      passageId: question.passage!.id,
      difficulty: 3,
      explanation: "Because.",
      source: "JAMB UTME 2019",
      licence: "Used with permission",
      options: [
        { label: "A", body: "واحد", isCorrect: false },
        { label: "B", body: "two", lang: "en", dir: "ltr", isCorrect: true },
      ],
    });
  });

  it("leaves out what was not filled in", () => {
    const input = formToInput({ ...complete(), year: " ", explanation: "  " });
    expect(input).not.toHaveProperty("topicId");
    expect(input).not.toHaveProperty("examCode");
    expect(input).not.toHaveProperty("year");
    expect(input).not.toHaveProperty("passageId");
    expect(input.explanation).toBe("");
    expect(input.options.map((o) => o.label)).toEqual(["A", "B"]);
  });

  it("trims the ends of text and changes nothing inside it", () => {
    const input = formToInput({ ...complete(), stem: "  Àmì ohùn\n\n$$\\frac{a}{b}$$  ", options: { A: " ẹ̀ ", B: "ọ́", C: "", D: "", E: "" } });
    expect(input.stem).toBe("Àmì ohùn\n\n$$\\frac{a}{b}$$");
    expect(input.options[0]?.body).toBe("ẹ̀");
  });

  it("accepts a draft that is not yet complete", () => {
    // No topic, no explanation, no options: the API allows this in a draft.
    expect(checkForm({ ...complete(), options: { A: "", B: "", C: "", D: "", E: "" }, correct: "" })).toEqual({});
    expect(hasErrors(checkForm(complete()))).toBe(false);
  });

  it("catches what the API's contract would refuse without explanation", () => {
    const errors = checkForm({ ...emptyForm(), year: "19", lang: "english!", options: { A: "x", B: "", C: "y", D: "", E: "" }, correct: "B" });
    expect(Object.keys(errors).sort()).toEqual(["lang", "licence", "options", "source", "stem", "subjectSlug", "year"]);
    expect(errors.options).toEqual(["Do not leave a gap: fill in the options before C.", "Option B is marked correct but is empty."]);
    expect(firstErrorField(errors)).toBe("subjectSlug");
    expect(checkForm({ ...complete(), year: "2101" }).year).toBeDefined();
    expect(checkForm({ ...complete(), year: "2019.5" }).year).toBeDefined();
    expect(checkForm({ ...complete(), year: "2100" }).year).toBeUndefined();
  });

  it("puts every message from the API under its field, keeping several for one field", () => {
    const placed = placeProblems([
      { field: "topicId", message: "Choose a topic." },
      { field: "options", message: "Give between two and five options." },
      { field: "options", message: "Mark exactly one option as the correct answer." },
      { field: "options[1].body", message: "Too long." },
      { field: "type", message: "A question's type cannot be changed." },
    ]);
    expect(placed.fields).toEqual({
      topicId: ["Choose a topic."],
      options: ["Give between two and five options.", "Mark exactly one option as the correct answer.", "Too long."],
    });
    expect(placed.other).toEqual(["A question's type cannot be changed."]);
    expect(firstErrorField(placed.fields)).toBe("topicId");
  });

  it("knows when the form has changed", () => {
    const a = formFromQuestion(question);
    expect(sameForm(a, formFromQuestion(question))).toBe(true);
    expect(sameForm(a, { ...a, stem: `${a.stem} ` })).toBe(false);
    expect(sameForm(a, { ...a, correct: "A" })).toBe(false);
  });
});
