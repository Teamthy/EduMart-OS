export type AdminSubject = { slug: string; name: string; lang: string; dir: "ltr" | "rtl"; exams: string[] };

type SubjectIn = { slug: string; name: string; lang: string; dir: "ltr" | "rtl" };

/**
 * One list of subjects from each exam's own list: a subject offered by two exams appears once
 * and remembers both. Sorted by name.
 */
export function mergeSubjects(perExam: readonly { examCode: string; subjects: readonly SubjectIn[] }[]): AdminSubject[] {
  const bySlug = new Map<string, AdminSubject>();
  for (const { examCode, subjects } of perExam) {
    for (const s of subjects) {
      const seen = bySlug.get(s.slug);
      if (seen) seen.exams.push(examCode);
      else bySlug.set(s.slug, { slug: s.slug, name: s.name, lang: s.lang, dir: s.dir, exams: [examCode] });
    }
  }
  return [...bySlug.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/** The exam whose catalogue page lists this subject's topics: the chosen one if it has the subject. */
export function examForTopics(subject: AdminSubject | undefined, chosenExam: string): string | undefined {
  if (!subject) return undefined;
  return subject.exams.includes(chosenExam) ? chosenExam : subject.exams[0];
}
