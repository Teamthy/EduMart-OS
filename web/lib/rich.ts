// Question text is Markdown with LaTeX, written by content editors. It is parsed into a small
// tree here and rendered as React elements, so nothing in a question can ever become HTML or
// script in the page. Only this subset is understood; anything else is shown as plain text.

export type Inline =
  | { type: "text"; text: string }
  | { type: "bold"; children: Inline[] }
  | { type: "italic"; children: Inline[] }
  | { type: "code"; text: string }
  | { type: "math"; tex: string }
  | { type: "break" };

export type Block =
  | { type: "paragraph"; children: Inline[] }
  | { type: "math"; tex: string }
  | { type: "table"; header: Inline[][]; rows: Inline[][][] }
  | { type: "list"; ordered: boolean; items: Inline[][] };

const TABLE_DIVIDER = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/;

function splitRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, "").replace(/\|$/, "");
  const cells: string[] = [];
  let current = "";
  let inMath = false;
  for (let i = 0; i < trimmed.length; i++) {
    const ch = trimmed[i]!;
    if (ch === "\\" && i + 1 < trimmed.length) {
      current += ch + trimmed[i + 1]!;
      i++;
    } else if (ch === "$") {
      inMath = !inMath;
      current += ch;
    } else if (ch === "|" && !inMath) {
      cells.push(current.trim());
      current = "";
    } else {
      current += ch;
    }
  }
  cells.push(current.trim());
  return cells;
}

/** Finds the closing delimiter, skipping backslash-escaped characters. Returns -1 if absent. */
function findClose(text: string, from: number, delimiter: string): number {
  for (let i = from; i < text.length; i++) {
    if (text[i] === "\\") {
      i++;
    } else if (text.startsWith(delimiter, i)) {
      return i;
    }
  }
  return -1;
}

export function parseInline(text: string): Inline[] {
  const out: Inline[] = [];
  let buffer = "";
  const flush = () => {
    if (buffer) out.push({ type: "text", text: buffer });
    buffer = "";
  };
  for (let i = 0; i < text.length; ) {
    const ch = text[i]!;
    if (ch === "\\" && i + 1 < text.length && "\\$*`|_".includes(text[i + 1]!)) {
      buffer += text[i + 1]!;
      i += 2;
      continue;
    }
    if (ch === "\n") {
      flush();
      out.push({ type: "break" });
      i++;
      continue;
    }
    if (ch === "$") {
      const end = findClose(text, i + 1, "$");
      const tex = end > i ? text.slice(i + 1, end) : "";
      // "$ 5" is money, not maths: real inline maths does not start or end with a space.
      if (end > i + 1 && tex.trim() === tex) {
        flush();
        out.push({ type: "math", tex });
        i = end + 1;
        continue;
      }
    }
    if (ch === "`") {
      const end = text.indexOf("`", i + 1);
      if (end > i + 1) {
        flush();
        out.push({ type: "code", text: text.slice(i + 1, end) });
        i = end + 1;
        continue;
      }
    }
    if (text.startsWith("**", i)) {
      const end = findClose(text, i + 2, "**");
      if (end > i + 2) {
        flush();
        out.push({ type: "bold", children: parseInline(text.slice(i + 2, end)) });
        i = end + 2;
        continue;
      }
    }
    if (ch === "*" || ch === "_") {
      const end = findClose(text, i + 1, ch);
      const inner = end > i ? text.slice(i + 1, end) : "";
      const wordBefore = i > 0 && /[\p{L}\p{N}]/u.test(text[i - 1]!);
      if (end > i + 1 && inner.trim() === inner && !inner.includes("\n") && !(ch === "_" && wordBefore)) {
        flush();
        out.push({ type: "italic", children: parseInline(inner) });
        i = end + 1;
        continue;
      }
    }
    buffer += ch;
    i++;
  }
  flush();
  return out;
}

export function parseRich(source: string): Block[] {
  const blocks: Block[] = [];
  const lines = source.replace(/\r\n?/g, "\n").split("\n");
  let paragraph: string[] = [];
  const flush = () => {
    if (paragraph.length) blocks.push({ type: "paragraph", children: parseInline(paragraph.join("\n")) });
    paragraph = [];
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    const trimmed = line.trim();
    if (trimmed === "") {
      flush();
      continue;
    }
    // Display maths: $$ ... $$ on one line or spanning several.
    if (trimmed.startsWith("$$")) {
      let tex = trimmed.slice(2);
      let closed = false;
      if (tex.endsWith("$$") && tex.length >= 2) {
        tex = tex.slice(0, -2);
        closed = true;
      } else {
        for (let j = i + 1; j < lines.length; j++) {
          const next = lines[j]!.trim();
          if (next.endsWith("$$")) {
            tex += "\n" + next.slice(0, -2);
            i = j;
            closed = true;
            break;
          }
          tex += "\n" + next;
        }
      }
      if (closed) {
        flush();
        blocks.push({ type: "math", tex: tex.trim() });
        continue;
      }
    }
    // A table: a row of cells followed by a divider row.
    if (trimmed.includes("|") && i + 1 < lines.length && TABLE_DIVIDER.test(lines[i + 1]!)) {
      flush();
      const header = splitRow(line).map(parseInline);
      const rows: Inline[][][] = [];
      i += 2;
      while (i < lines.length && lines[i]!.trim() !== "" && lines[i]!.includes("|")) {
        const cells = splitRow(lines[i]!).map(parseInline);
        while (cells.length < header.length) cells.push([]);
        rows.push(cells.slice(0, header.length));
        i++;
      }
      i--;
      blocks.push({ type: "table", header, rows });
      continue;
    }
    const item = /^(?:([-*•])|(\d{1,3})[.)])\s+(.*)$/.exec(trimmed);
    if (item && paragraph.length === 0) {
      const ordered = item[2] !== undefined;
      const last = blocks[blocks.length - 1];
      const previousLineBlank = i === 0 || lines[i - 1]!.trim() === "";
      if (last?.type === "list" && last.ordered === ordered && !previousLineBlank) {
        last.items.push(parseInline(item[3]!));
      } else {
        blocks.push({ type: "list", ordered, items: [parseInline(item[3]!)] });
      }
      continue;
    }
    paragraph.push(trimmed);
  }
  flush();
  return blocks;
}

/** True when the text contains maths, so the caller knows whether to load the maths renderer. */
export function hasMath(blocks: Block[]): boolean {
  const inline = (nodes: Inline[]): boolean =>
    nodes.some((n) => n.type === "math" || ((n.type === "bold" || n.type === "italic") && inline(n.children)));
  return blocks.some((b) => {
    switch (b.type) {
      case "math":
        return true;
      case "paragraph":
        return inline(b.children);
      case "list":
        return b.items.some(inline);
      case "table":
        return b.header.some(inline) || b.rows.some((r) => r.some(inline));
    }
  });
}
