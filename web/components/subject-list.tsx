import { SubjectRow } from "@/components/subject-row";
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
          <h2 id={`group-${group}`} className="title-section mb-2.5">
            {GROUP_NAMES[group] ?? group}
          </h2>
          <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {items.map((s, i) => (
              <li key={s.id}>
                <SubjectRow href={`/exams/${examCode}/${s.slug}`} name={s.name} detail={`${s.publishedQuestions} questions`} index={i} compulsory={s.isCompulsory} />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
