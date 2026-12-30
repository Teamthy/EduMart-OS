import { LandingFooter, LandingHeader } from "@/components/landing/chrome";
import { FALLBACK_PRICES, ForClasses, Plans, type Prices } from "@/components/landing/classes-plans";
import { ClosingCall, Questions } from "@/components/landing/faq-cta";
import { Hero } from "@/components/landing/hero";
import { Exams, Features, HowItWorks, Reasons } from "@/components/landing/product";
import { FALLBACK_UTME_SUBJECTS, Subjects, type SubjectChip } from "@/components/landing/subjects";
import { getPricing, listExamSubjects } from "@/lib/api/server";

// Rendered on request so that building the site does not need the API to be running.
export const dynamic = "force-dynamic";

const EXAM = "utme";
// The compulsory UTME subject, used for the free set when the live list cannot be read.
const DEFAULT_TRY_SUBJECT = "english-language";

/** The live subject list, or the seeded names if the API cannot be reached: this page must always render. */
async function loadSubjects(): Promise<{ subjects: SubjectChip[]; trySubject: string }> {
  try {
    const live = await listExamSubjects(EXAM);
    if (live && live.length > 0) {
      const withQuestions = live.filter((s) => s.publishedQuestions > 0);
      const first = withQuestions.find((s) => s.isCompulsory) ?? withQuestions[0];
      return { subjects: live.map((s) => ({ slug: s.slug, name: s.name })), trySubject: first?.slug ?? DEFAULT_TRY_SUBJECT };
    }
  } catch (err) {
    console.error("Home page: subject list unavailable, showing the built-in list.", err);
  }
  return { subjects: FALLBACK_UTME_SUBJECTS, trySubject: DEFAULT_TRY_SUBJECT };
}

async function loadPrices(): Promise<Prices> {
  try {
    return await getPricing();
  } catch (err) {
    console.error("Home page: prices unavailable, showing the built-in ones.", err);
    return FALLBACK_PRICES;
  }
}

export default async function LandingPage() {
  const [{ subjects, trySubject }, prices] = await Promise.all([loadSubjects(), loadPrices()]);
  const tryHref = `/try/${EXAM}/${trySubject}`;
  return (
    <>
      <LandingHeader />
      <main id="main">
        <Hero tryHref={tryHref} />
        <Exams />
        <Features />
        <Reasons />
        <HowItWorks />
        <Subjects subjects={subjects} />
        <ForClasses />
        <Plans prices={prices} />
        <Questions prices={prices} />
        <ClosingCall tryHref={tryHref} />
      </main>
      <LandingFooter />
    </>
  );
}
