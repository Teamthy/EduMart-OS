import { describe, expect, it } from "vitest";
import { NOTE_MAX, reasonLabel, REPORT_REASONS, reportProblem, tidyExcerpt } from "@/lib/reports";

describe("question reports", () => {
  it("offers every reason the API accepts, with 'something else' last", () => {
    expect(REPORT_REASONS.map((r) => r.value)).toEqual(["wrong_answer", "unclear", "typo", "bad_explanation", "other"]);
    expect(reasonLabel("typo")).toBe("There is a typing mistake");
  });

  it("needs a reason, and words when the reason is 'something else'", () => {
    expect(reportProblem(null, "")).toBe("Choose what is wrong.");
    expect(reportProblem("typo", "")).toBeNull();
    expect(reportProblem("other", "   ")).toBe("Tell us what is wrong.");
    expect(reportProblem("other", "The diagram is missing")).toBeNull();
    expect(reportProblem("typo", "x".repeat(NOTE_MAX))).toBeNull();
    expect(reportProblem("typo", "x".repeat(NOTE_MAX + 1))).toMatch(/under 500/);
  });

  it("drops a formula the excerpt cut in half, and marks the cut", () => {
    expect(tidyExcerpt("What is $2 + 2$?")).toBe("What is $2 + 2$?");
    expect(tidyExcerpt("Take $\\pi = \\frac{22}{7}$ and $r = 7")).toBe("Take $\\pi = \\frac{22}{7}$ and…");
    expect(tidyExcerpt("It costs \\$5 and $x")).toBe("It costs \\$5 and…");
    expect(tidyExcerpt("a".repeat(160))).toBe(`${"a".repeat(160)}…`);
    expect(tidyExcerpt("a".repeat(159))).toBe("a".repeat(159));
  });
});
