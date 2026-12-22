import { describe, expect, it } from "vitest";
import { formatScore } from "@/lib/format";
import { inCatalogueOrder, initialSitting, SITTING_SIZE, toggleSitting } from "@/lib/mock/sitting";

const subjects = [
  { id: "1", slug: "english", isCompulsory: true },
  { id: "2", slug: "maths", isCompulsory: false },
  { id: "3", slug: "physics", isCompulsory: false },
  { id: "4", slug: "chemistry", isCompulsory: false },
  { id: "5", slug: "biology", isCompulsory: false },
  { id: "6", slug: "economics", isCompulsory: false },
];
const by = (slug: string) => subjects.find((s) => s.slug === slug)!;

describe("initialSitting", () => {
  it.each([
    ["no saved subjects: only the compulsory one", [], ["english"]],
    ["saved subjects are ticked, in catalogue order", ["4", "2"], ["english", "maths", "chemistry"]],
    ["saving the compulsory one does not tick it twice", ["1", "3"], ["english", "physics"]],
    ["more saved than fit: the first that fit", ["6", "5", "4", "3", "2"], ["english", "maths", "physics", "chemistry"]],
    ["unknown ids are ignored", ["99"], ["english"]],
  ])("%s", (_name, saved, chosen) => {
    expect(initialSitting(subjects, saved)).toEqual(chosen);
    expect(initialSitting(subjects, saved).length).toBeLessThanOrEqual(SITTING_SIZE);
  });
});

describe("toggleSitting", () => {
  it("ticks and unticks", () => {
    expect(toggleSitting(["english"], by("maths"))).toEqual(["english", "maths"]);
    expect(toggleSitting(["english", "maths"], by("maths"))).toEqual(["english"]);
  });

  it("never unticks a compulsory subject", () => {
    expect(toggleSitting(["english", "maths"], by("english"))).toEqual(["english", "maths"]);
  });

  it("refuses a tick beyond the sitting size", () => {
    const full = ["english", "maths", "physics", "chemistry"];
    expect(toggleSitting(full, by("biology"))).toEqual(full);
    expect(toggleSitting(full, by("physics"))).toEqual(["english", "maths", "chemistry"]);
  });
});

describe("inCatalogueOrder", () => {
  it("sends the subjects in the catalogue's order whatever order they were ticked in", () => {
    expect(inCatalogueOrder(["biology", "english", "maths"], subjects)).toEqual(["english", "maths", "biology"]);
  });
});

describe("formatScore", () => {
  it.each([
    [250, "250"],
    [62.5, "62.5"],
    [33.333333, "33.33"],
    [0, "0"],
    [70.00000001, "70"],
  ])("%d reads %s", (value, text) => {
    expect(formatScore(value)).toBe(text);
  });
});
