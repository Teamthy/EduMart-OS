import { describe, expect, it } from "vitest";
import { examForTopics, mergeSubjects } from "@/lib/admin/catalogue";
import { auditChanges, coveragePercent, importableRows, isAccountId, similarityPercent, sortCoverage } from "@/lib/admin/format";
import { checkImportFile, formatBytes, MAX_IMPORT_BYTES, utf8Bytes } from "@/lib/admin/import-file";
import { filtersFromSearch, filtersToQuery, filtersToSearch, NO_FILTERS } from "@/lib/admin/question-filters";
import { nextInQueue } from "@/lib/admin/queue";

describe("import file checks", () => {
  it("accepts csv and json by extension, whatever the case", () => {
    expect(checkImportFile({ name: "Questions.CSV", size: 10 })).toEqual({ ok: true, format: "csv" });
    expect(checkImportFile({ name: "q.v2.json", size: 10 })).toEqual({ ok: true, format: "json" });
  });

  it("refuses other kinds of file, empty files and files over 2 MB before anything is sent", () => {
    expect(checkImportFile({ name: "questions.xlsx", size: 10 })).toMatchObject({ ok: false, message: expect.stringContaining(".csv or .json") });
    expect(checkImportFile({ name: "csv", size: 10 }).ok).toBe(false);
    expect(checkImportFile({ name: "q.csv", size: 0 })).toMatchObject({ ok: false, message: "That file is empty." });
    expect(checkImportFile({ name: "q.csv", size: MAX_IMPORT_BYTES }).ok).toBe(true);
    expect(checkImportFile({ name: "q.csv", size: MAX_IMPORT_BYTES + 1 })).toMatchObject({ ok: false, message: expect.stringContaining("2 MB") });
  });

  it("counts bytes, not letters", () => {
    expect(utf8Bytes("abc")).toBe(3);
    expect(utf8Bytes("ẹ̀")).toBeGreaterThan(2);
    expect(utf8Bytes("ما")).toBe(4);
    expect(formatBytes(900)).toBe("900 bytes");
    expect(formatBytes(2048)).toBe("2 KB");
    expect(formatBytes(3 * 1024 * 1024)).toBe("3.0 MB");
  });
});

describe("admin formatting", () => {
  it("recognises the shape of an account ID", () => {
    expect(isAccountId("c502cfcc-4145-45de-a0a0-5a9c6c1961b8")).toBe(true);
    expect(isAccountId("  C502CFCC-4145-45DE-A0A0-5A9C6C1961B8 ")).toBe(true);
    expect(isAccountId("c502cfcc41454 5dea0a05a9c6c1961b8")).toBe(false);
    expect(isAccountId("ada@example.com")).toBe(false);
    expect(isAccountId("")).toBe(false);
  });

  it("never rounds a close match up to an exact one", () => {
    expect(similarityPercent(1)).toBe("100%");
    expect(similarityPercent(0.996)).toBe("99%");
    expect(similarityPercent(0.6)).toBe("60%");
  });

  it("counts what a commit would import", () => {
    const counts = { total: 10, valid: 5, error: 2, duplicate: 3 };
    expect(importableRows(counts, false)).toBe(5);
    expect(importableRows(counts, true)).toBe(8);
  });

  it("sorts coverage by the biggest shortfall and caps the bar", () => {
    const rows = [
      { examCode: "utme", subjectName: "Physics", publishedQuestions: 39, formatQuestionCount: 40 },
      { examCode: "utme", subjectName: "English", publishedQuestions: 10, formatQuestionCount: 60 },
      { examCode: "wassce", subjectName: "Art", publishedQuestions: 5, formatQuestionCount: 0 },
      { examCode: "utme", subjectName: "Biology", publishedQuestions: 50, formatQuestionCount: 40 },
    ];
    expect(sortCoverage(rows).map((r) => r.subjectName)).toEqual(["English", "Physics", "Art", "Biology"]);
    expect(coveragePercent(10, 60)).toBe(17);
    expect(coveragePercent(50, 40)).toBe(100);
    expect(coveragePercent(5, 0)).toBe(100);
  });

  it("lists only what an audit entry changed", () => {
    expect(auditChanges({ status: "in_review" }, { status: "draft", note: "Fix the key" })).toEqual([
      { key: "status", before: "in_review", after: "draft" },
      { key: "note", before: "—", after: "Fix the key" },
    ]);
    expect(auditChanges({ roles: ["editor"], stem: "same" }, { roles: ["admin", "editor"], stem: "same" })).toEqual([{ key: "roles", before: '["editor"]', after: '["admin","editor"]' }]);
    expect(auditChanges(undefined, { topicId: null, explanation: "" })).toEqual([
      { key: "topicId", before: "—", after: "none" },
      { key: "explanation", before: "—", after: "(empty)" },
    ]);
    expect(auditChanges(undefined, undefined)).toEqual([]);
  });
});

describe("question filters", () => {
  it("reads filters from the address and writes them back", () => {
    const f = filtersFromSearch(new URLSearchParams("status=draft&mine=1&subject=mathematics&q=solve&bogus=1"));
    expect(f).toEqual({ ...NO_FILTERS, status: "draft", mine: true, subject: "mathematics", q: "solve" });
    expect(filtersToSearch(f)).toBe("?status=draft&subject=mathematics&mine=1&q=solve");
    expect(filtersToSearch(NO_FILTERS)).toBe("");
    expect(filtersFromSearch(new URLSearchParams("status=deleted")).status).toBe("");
  });

  it("sends the API only what it will accept", () => {
    expect(filtersToQuery(NO_FILTERS)).toEqual({});
    expect(filtersToQuery({ ...NO_FILTERS, q: "a", year: "20" })).toEqual({});
    expect(filtersToQuery({ ...NO_FILTERS, q: " ab ", year: "2019", status: "in_review", exam: "utme", subject: "physics", mine: true })).toEqual({
      q: "ab",
      year: 2019,
      status: "in_review",
      examCode: "utme",
      subjectSlug: "physics",
      mine: true,
    });
  });
});

describe("admin catalogue", () => {
  const merged = mergeSubjects([
    { examCode: "utme", subjects: [{ slug: "mathematics", name: "Mathematics", lang: "en", dir: "ltr" }, { slug: "arabic", name: "Arabic", lang: "ar", dir: "rtl" }] },
    { examCode: "wassce", subjects: [{ slug: "mathematics", name: "Mathematics", lang: "en", dir: "ltr" }, { slug: "yoruba", name: "Yoruba", lang: "yo", dir: "ltr" }] },
  ]);

  it("lists each subject once with the exams that offer it", () => {
    expect(merged.map((s) => [s.slug, s.exams])).toEqual([
      ["arabic", ["utme"]],
      ["mathematics", ["utme", "wassce"]],
      ["yoruba", ["wassce"]],
    ]);
    expect(merged[0]).toMatchObject({ lang: "ar", dir: "rtl" });
  });

  it("reads topics from the chosen exam when it has the subject, else from one that does", () => {
    expect(examForTopics(merged[1], "wassce")).toBe("wassce");
    expect(examForTopics(merged[1], "")).toBe("utme");
    expect(examForTopics(merged[2], "utme")).toBe("wassce");
    expect(examForTopics(undefined, "utme")).toBeUndefined();
  });
});

describe("review queue", () => {
  it("moves on to the question after the current one, then back, then stops", () => {
    expect(nextInQueue(["a", "b", "c"], "a")).toBe("b");
    expect(nextInQueue(["a", "b", "c"], "c")).toBe("b");
    expect(nextInQueue(["a"], "a")).toBeUndefined();
    expect(nextInQueue(["a", "b"], "z")).toBe("a");
    expect(nextInQueue([], "a")).toBeUndefined();
  });
});
