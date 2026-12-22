import Link from "next/link";
import type { ExamSubject } from "@/lib/api/client";

const GROUP_NAMES: Record<string, string> = {
  core: "Core subjects",
  science: "Science and mathematics",
  humanities: "Arts and humanities",
  languages: "Languages",
  business: "Business",
  technical: "Technical",
  "home-economics": "Home economics",
  trade: "Trade subjects",
};

/** Subjects of one exam, grouped. Rendered on the server; contains no client JavaScript. */
export function SubjectList({ examCode, subjects }: { examCode: string; subjects: ExamSubject[] }) {
  const groups = new Map<string, ExamSubject[]>();
  for (const s of subjects) {
    groups.set(s.group, [...(groups.get(s.group) ?? []), s]);
  }
  return (
    <div className="space-y-6">
      {[...groups.entries()].map(([group, items]) => (
        <section key={group} aria-labelledby={`group-${group}`}>
          <h2 id={`group-${group}`} className="mb-2 text-base font-bold">
            {GROUP_NAMES[group] ?? group}
          </h2>
          <ul className="grid gap-2 sm:grid-cols-2">
            {items.map((s) => (
              <li key={s.id}>
                <Link
                  href={`/exams/${examCode}/${s.slug}`}
                  className="card flex min-h-14 items-center justify-between gap-3 active:bg-brand-50"
                >
                  <span className="font-semibold">
                    {s.name}
                    {s.isCompulsory ? <span className="ml-2 rounded bg-brand-100 px-1.5 py-0.5 text-xs font-bold text-brand-800">Compulsory</span> : null}
                  </span>
                  <span className="shrink-0 text-sm text-muted">{s.publishedQuestions} questions</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
