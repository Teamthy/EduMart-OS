"use client";

import { Component, Fragment, lazy, Suspense, useMemo, type ReactNode } from "react";
import { parseRich, type Block, type Inline } from "@/lib/rich";

// Until the maths renderer arrives (or if it cannot be downloaded) the formula's source is
// shown, which is still readable.
function MathFallback({ tex }: { tex: string }) {
  return (
    <code dir="ltr" className="font-mono text-[0.95em]">
      {tex}
    </code>
  );
}

const MathView = lazy(() => import("./math-view"));

class MathBoundary extends Component<{ fallback: ReactNode; children: ReactNode }, { failed: boolean }> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}

function Formula({ tex, display }: { tex: string; display: boolean }) {
  const fallback = <MathFallback tex={tex} />;
  return (
    <MathBoundary fallback={fallback}>
      <Suspense fallback={fallback}>
        <MathView tex={tex} display={display} />
      </Suspense>
    </MathBoundary>
  );
}

function inline(nodes: Inline[]): ReactNode {
  return nodes.map((n, i) => {
    switch (n.type) {
      case "text":
        return <Fragment key={i}>{n.text}</Fragment>;
      case "break":
        return <br key={i} />;
      case "bold":
        return <strong key={i}>{inline(n.children)}</strong>;
      case "italic":
        return <em key={i}>{inline(n.children)}</em>;
      case "code":
        return <MathFallback key={i} tex={n.text} />;
      case "math":
        return <Formula key={i} tex={n.tex} display={false} />;
    }
  });
}

function block(b: Block, i: number): ReactNode {
  switch (b.type) {
    case "paragraph":
      return <p key={i}>{inline(b.children)}</p>;
    case "math":
      return <Formula key={i} tex={b.tex} display />;
    case "list": {
      const Tag = b.ordered ? "ol" : "ul";
      return (
        <Tag key={i} className={`space-y-1 ps-6 ${b.ordered ? "list-decimal" : "list-disc"}`}>
          {b.items.map((item, j) => (
            <li key={j}>{inline(item)}</li>
          ))}
        </Tag>
      );
    }
    case "table":
      return (
        // A wide table scrolls inside its own box instead of stretching the page.
        <div key={i} className="overflow-x-auto" tabIndex={0} role="group" aria-label="Table">
          <table className="border-collapse text-start text-[0.95em]">
            <thead>
              <tr>
                {b.header.map((cell, j) => (
                  <th key={j} scope="col" className="border border-border bg-lavender-tint px-3 py-1.5 text-start font-semibold">
                    {inline(cell)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {b.rows.map((row, j) => (
                <tr key={j}>
                  {row.map((cell, k) => (
                    <td key={k} className="border border-border bg-white px-3 py-1.5">
                      {inline(cell)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
  }
}

/**
 * Renders question text: paragraphs, emphasis, lists, tables and formulas. `lang` and `dir`
 * are set on the wrapper so each language gets the right fonts, hyphenation and direction,
 * and a screen reader the right voice.
 */
export function RichText({ source, lang, dir, className }: { source: string; lang?: string; dir?: "ltr" | "rtl"; className?: string }) {
  const blocks = useMemo(() => parseRich(source), [source]);
  return (
    <div lang={lang} dir={dir ?? "auto"} className={`space-y-3 break-words ${className ?? ""}`}>
      {blocks.map(block)}
    </div>
  );
}
