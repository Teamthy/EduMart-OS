import Link from "next/link";
import { SectionHeading } from "./parts";

export type SubjectChip = { slug: string; name: string };

/** The UTME subjects as seeded, shown when the API cannot be reached so the page still renders. */
export const FALLBACK_UTME_SUBJECTS: SubjectChip[] = [
  { slug: "english-language", name: "Use of English" },
  { slug: "mathematics", name: "Mathematics" },
  { slug: "physics", name: "Physics" },
  { slug: "chemistry", name: "Chemistry" },
  { slug: "biology", name: "Biology" },
  { slug: "agricultural-science", name: "Agricultural Science" },
  { slug: "computer-studies", name: "Computer Studies" },
  { slug: "geography", name: "Geography" },
  { slug: "physical-and-health-education", name: "Physical and Health Education" },
  { slug: "literature-in-english", name: "Literature in English" },
  { slug: "government", name: "Government" },
  { slug: "history", name: "History" },
  { slug: "economics", name: "Economics" },
  { slug: "christian-religious-studies", name: "Christian Religious Studies" },
  { slug: "islamic-studies", name: "Islamic Studies" },
  { slug: "music", name: "Music" },
  { slug: "visual-art", name: "Art" },
  { slug: "french", name: "French" },
  { slug: "arabic", name: "Arabic" },
  { slug: "hausa", name: "Hausa" },
  { slug: "igbo", name: "Igbo" },
  { slug: "yoruba", name: "Yoruba" },
  { slug: "commerce", name: "Commerce" },
  { slug: "accounting", name: "Principles of Accounts" },
  { slug: "home-economics", name: "Home Economics" },
];

export function Subjects({ subjects }: { subjects: SubjectChip[] }) {
  return (
    <section id="subjects" aria-labelledby="subjects-heading" className="page flex scroll-mt-4 flex-col gap-5">
      <SectionHeading id="subjects-heading" label="Subjects" title="Every JAMB subject, in one place">
        Maths notation, diagrams, comprehension passages, Nigerian languages with full tone marks, and Arabic from right to left.
      </SectionHeading>
      <ul className="flex flex-wrap gap-2">
        {subjects.map((s) => (
          <li key={s.slug}>
            <Link
              href={`/exams/utme/${s.slug}`}
              prefetch={false}
              className="inline-flex min-h-11 items-center rounded-full border border-border bg-white px-4 text-sm font-semibold text-ink active:bg-lavender-tint"
            >
              {s.name}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
