import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import katex from "katex";
import { describe, expect, it } from "vitest";
import { hasMath, parseInline, parseRich, type Block, type Inline } from "@/lib/rich";

const text = (t: string): Inline => ({ type: "text", text: t });

describe("parseInline", () => {
  it("reads inline maths", () => {
    expect(parseInline("Solve $x^2-5x-14=0$ now")).toEqual([text("Solve "), { type: "math", tex: "x^2-5x-14=0" }, text(" now")]);
  });

  it("keeps backslashes and escaped dollars inside maths", () => {
    expect(parseInline("$\\frac{1}{2}$")).toEqual([{ type: "math", tex: "\\frac{1}{2}" }]);
    expect(parseInline("$a\\$b$")).toEqual([{ type: "math", tex: "a\\$b" }]);
  });

  it("treats a lone or spaced dollar as money, not maths", () => {
    expect(parseInline("It costs $5 today")).toEqual([text("It costs $5 today")]);
    expect(parseInline("from $ 5 to $ 9")).toEqual([text("from $ 5 to $ 9")]);
    expect(parseInline("price \\$5 and \\$9")).toEqual([text("price $5 and $9")]);
  });

  it("reads bold, italic and code, and nests maths in bold", () => {
    expect(parseInline("**Note:** *very* `x`")).toEqual([
      { type: "bold", children: [text("Note:")] },
      text(" "),
      { type: "italic", children: [text("very")] },
      text(" "),
      { type: "code", text: "x" },
    ]);
    expect(parseInline("**$x$**")).toEqual([{ type: "bold", children: [{ type: "math", tex: "x" }] }]);
  });

  it("leaves unmatched markers and snake_case alone", () => {
    expect(parseInline("2 * 3 = 6")).toEqual([text("2 * 3 = 6")]);
    expect(parseInline("a_b_c and 5 * 2 * 1")).toEqual([text("a_b_c and 5 * 2 * 1")]);
  });

  it("never produces HTML: tags stay text", () => {
    const nodes = parseInline('<img src=x onerror="alert(1)"> <script>x</script>');
    expect(nodes).toEqual([text('<img src=x onerror="alert(1)"> <script>x</script>')]);
  });

  it("keeps Nigerian-language diacritics and Arabic intact", () => {
    for (const s of ["ẹ̀kọ́ ọmọ ṣe gbogbo ǹ ń", "ị ọ ụ ṅ", "ɓ ɗ ƙ ƴ", "كتاب، قلم، بيت", "élève à l'école"]) {
      expect(parseInline(s)).toEqual([text(s)]);
    }
  });
});

describe("parseRich", () => {
  it("splits paragraphs on blank lines and keeps single line breaks", () => {
    expect(parseRich("one\ntwo\n\nthree")).toEqual<Block[]>([
      { type: "paragraph", children: [text("one"), { type: "break" }, text("two")] },
      { type: "paragraph", children: [text("three")] },
    ]);
  });

  it("reads display maths on one line and across lines", () => {
    expect(parseRich("Find:\n$$x = \\frac{a}{b}$$\nwhere a > 0")).toEqual<Block[]>([
      { type: "paragraph", children: [text("Find:")] },
      { type: "math", tex: "x = \\frac{a}{b}" },
      { type: "paragraph", children: [text("where a > 0")] },
    ]);
    expect(parseRich("$$\na+b\n$$")).toEqual<Block[]>([{ type: "math", tex: "a+b" }]);
  });

  it("reads a table, including maths with a bar inside a cell", () => {
    const blocks = parseRich("Scores:\n\n| Score | Frequency |\n|---|---|\n| 1 | 4 |\n| $|x|$ | 6 |\n\nFind the mean.");
    expect(blocks).toHaveLength(3);
    const table = blocks[1]!;
    expect(table.type).toBe("table");
    if (table.type !== "table") return;
    expect(table.header).toEqual([[text("Score")], [text("Frequency")]]);
    expect(table.rows).toEqual([
      [[text("1")], [text("4")]],
      [[{ type: "math", tex: "|x|" }], [text("6")]],
    ]);
  });

  it("pads short table rows and drops extra cells", () => {
    const table = parseRich("| a | b |\n|---|---|\n| 1 |\n| 1 | 2 | 3 |")[0]!;
    if (table.type !== "table") throw new Error("not a table");
    expect(table.rows.map((r) => r.length)).toEqual([2, 2]);
  });

  it("reads lists", () => {
    expect(parseRich("- one\n- two\n\n1. first\n2. second")).toEqual<Block[]>([
      { type: "list", ordered: false, items: [[text("one")], [text("two")]] },
      { type: "list", ordered: true, items: [[text("first")], [text("second")]] },
    ]);
  });

  it("reports whether maths is present", () => {
    expect(hasMath(parseRich("plain ₦500"))).toBe(false);
    expect(hasMath(parseRich("| a |\n|---|\n| $x$ |"))).toBe(true);
    expect(hasMath(parseRich("**$x$**"))).toBe(true);
  });
});

// Every formula in the seed data must be something KaTeX can typeset; otherwise a student
// would see raw source. This reads the real seed files.
describe("seed content", () => {
  const dir = join(__dirname, "../../api/seed/subjects");
  const formulas: { where: string; tex: string; display: boolean }[] = [];
  const collect = (where: string, source: string) => {
    const walk = (nodes: Inline[]) => {
      for (const n of nodes) {
        if (n.type === "math") formulas.push({ where, tex: n.tex, display: false });
        if (n.type === "bold" || n.type === "italic") walk(n.children);
      }
    };
    for (const b of parseRich(source)) {
      if (b.type === "math") formulas.push({ where, tex: b.tex, display: true });
      if (b.type === "paragraph") walk(b.children);
      if (b.type === "list") b.items.forEach(walk);
      if (b.type === "table") [b.header, ...b.rows].forEach((row) => row.forEach(walk));
    }
  };
  let unbalanced: string[] = [];
  for (const file of readdirSync(dir)) {
    const data = JSON.parse(readFileSync(join(dir, file), "utf8"));
    const check = (where: string, source: string) => {
      collect(where, source);
      // After parsing, a "$" left in plain text means a formula was not recognised.
      const leftover = JSON.stringify(parseRich(source)).match(/"type":"text","text":"[^"]*\$/);
      if (leftover) unbalanced.push(`${where}: ${source.slice(0, 80)}`);
    };
    for (const p of data.passages ?? []) check(`${file} passage`, p.body);
    data.questions.forEach((q: { stem: string; explanation: string; options: { body: string }[] }, i: number) => {
      check(`${file} q${i + 1} stem`, q.stem);
      check(`${file} q${i + 1} explanation`, q.explanation);
      q.options.forEach((o) => check(`${file} q${i + 1} option`, o.body));
    });
  }

  it("has formulas to check", () => {
    expect(formulas.length).toBeGreaterThan(300);
  });

  it("leaves no stray dollar signs in any seeded text", () => {
    expect(unbalanced).toEqual([]);
    unbalanced = [];
  });

  it("typesets every formula without error", () => {
    const failures: string[] = [];
    for (const f of formulas) {
      try {
        katex.renderToString(f.tex, { displayMode: f.display, throwOnError: true, strict: "ignore", trust: false });
      } catch (err) {
        failures.push(`${f.where}: ${f.tex} — ${(err as Error).message}`);
      }
    }
    expect(failures).toEqual([]);
  });
});
