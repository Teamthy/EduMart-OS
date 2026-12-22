import Link from "next/link";
import { BAND, SectionTitle, WRAP } from "./parts";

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
    <section id="subjects" aria-labelledby="subjects-heading" className={`bg-white ${BAND}`}>
      <div className={`${WRAP} flex flex-col gap-6 lg:gap-8`}>
        <div className="flex flex-col gap-3">
          <SectionTitle id="subjects-heading">Every JAMB subject.</SectionTitle>
          <p className="max-w-[34rem] text-base leading-normal text-muted lg:text-lg">
            Maths notation, diagrams, passages, Nigerian languages with full tone marks, and Arabic from right to left.
          </p>
        </div>
        <ul className="flex flex-wrap gap-2 lg:gap-2.5">
          {subjects.map((s) => (
            <li key={s.slug}>
              <Link href={`/exams/utme/${s.slug}`} prefetch={false} className="inline-flex min-h-11 items-center rounded-full bg-ground px-4 text-sm font-semibold text-ink no-underline active:bg-lavender-tint">
                {s.name}
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
