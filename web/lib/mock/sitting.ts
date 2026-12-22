// Choosing the subjects of a full sitting. Pure, so the rules can be tested without a screen.

/**
 * How many subjects make a full sitting (UTME: Use of English and three more). The API is the
 * authority: it validates the choice and answers 422 with a message, which the screen shows.
 * This number only decides how many boxes the student may tick before asking.
 */
export const SITTING_SIZE = 4;

export type SittingSubject = { id: string; slug: string; isCompulsory: boolean };

/** Compulsory subjects, then the student's saved subjects in catalogue order, up to the size. */
export function initialSitting(subjects: readonly SittingSubject[], savedIds: readonly string[], size = SITTING_SIZE): string[] {
  const chosen = subjects.filter((s) => s.isCompulsory).map((s) => s.slug);
  for (const s of subjects) {
    if (chosen.length >= size) break;
    if (!s.isCompulsory && savedIds.includes(s.id)) chosen.push(s.slug);
  }
  return chosen;
}

/** Ticks or unticks a subject. A compulsory subject stays; a tick beyond the size is refused. */
export function toggleSitting(chosen: readonly string[], subject: SittingSubject, size = SITTING_SIZE): string[] {
  if (subject.isCompulsory) return [...chosen];
  if (chosen.includes(subject.slug)) return chosen.filter((slug) => slug !== subject.slug);
  return chosen.length >= size ? [...chosen] : [...chosen, subject.slug];
}

/** The chosen subjects in catalogue order, which is the order the exam presents them in. */
export function inCatalogueOrder(chosen: readonly string[], subjects: readonly SittingSubject[]): string[] {
  return subjects.filter((s) => chosen.includes(s.slug)).map((s) => s.slug);
}
