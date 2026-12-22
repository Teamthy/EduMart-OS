"use client";

import katex from "katex";
import "katex/dist/katex.min.css";

/**
 * Typesets one formula. KaTeX and its stylesheet live in this file only, and this file is
 * loaded on demand, so a question without maths never downloads them.
 */
export default function MathView({ tex, display }: { tex: string; display: boolean }) {
  // KaTeX escapes its input and, with trust off, emits no links, scripts or raw HTML.
  const html = katex.renderToString(tex, { displayMode: display, throwOnError: false, strict: "ignore", trust: false, output: "htmlAndMathml" });
  const Tag = display ? "div" : "span";
  return <Tag dir="ltr" className={display ? "my-2 overflow-x-auto overflow-y-hidden py-1" : undefined} dangerouslySetInnerHTML={{ __html: html }} />;
}
