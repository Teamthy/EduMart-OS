import Link from "next/link";
import { Icon, type IconName } from "@/components/icons";
import { SectionHeading, StatusTag } from "./parts";

const EXAMS: { name: string; text: string; colour: string; href?: string }[] = [
  { name: "JAMB UTME", text: "Four subjects, 180 questions, two hours. Practise each subject by topic today.", colour: "bg-lavender", href: "/exams/utme" },
  { name: "WAEC WASSCE", text: "Objective practice by subject and topic, with a worked answer for every question.", colour: "bg-orange", href: "/exams/wassce" },
  { name: "NECO SSCE", text: "The same practice tools, with NECO papers.", colour: "bg-sky" },
  { name: "Post-UTME", text: "Screening test practice, school by school.", colour: "bg-pink" },
];

export function Exams() {
  return (
    <section id="exams" aria-labelledby="exams-heading" className="page flex scroll-mt-4 flex-col gap-5">
      <SectionHeading id="exams-heading" label="Exams" title="One app for the exams that decide your next step" />
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4 lg:gap-4">
        {EXAMS.map((exam) => (
          <li key={exam.name} className={`flex flex-col gap-2 rounded-hero p-5 ${exam.colour}`}>
            <StatusTag tone="onColour">{exam.href ? "Available" : "Coming later"}</StatusTag>
            <h3 className="font-display text-lg font-bold">{exam.name}</h3>
            <p className="text-13 leading-normal text-ink-soft">{exam.text}</p>
            {exam.href ? (
              <Link href={exam.href} className="mt-auto inline-flex min-h-11 items-center gap-1 self-start text-sm font-semibold text-ink underline underline-offset-4">
                See subjects
                <Icon name="chevron" size={16} />
              </Link>
            ) : null}
          </li>
        ))}
      </ul>
    </section>
  );
}

const FEATURES: { title: string; text: string; icon: IconName; colour: string; status?: string }[] = [
  { title: "Practise by topic", text: "Choose a subject, a topic and how many questions. Answer at your own pace.", icon: "practice", colour: "bg-lavender" },
  { title: "Worked answers", text: "Every question explains why the right answer is right, step by step.", icon: "check", colour: "bg-mint" },
  { title: "Timed mock exams", text: "Subject tabs, a question grid, a countdown and automatic submit when time runs out.", icon: "clock", colour: "bg-orange", status: "Coming soon" },
  { title: "Past questions by year", text: "Sit a full year's paper, or practise it with explanations switched on.", icon: "book", colour: "bg-sky", status: "Coming later" },
  { title: "Know your weak topics", text: "Every question you miss is kept in a review list, so you can see where marks were lost and try again.", icon: "progress", colour: "bg-pink" },
  { title: "Works without data", text: "Download a subject on Wi-Fi and keep practising when your data runs out.", icon: "download", colour: "bg-orange", status: "Coming later" },
];

export function Features() {
  return (
    <section id="features" aria-labelledby="features-heading" className="page flex scroll-mt-4 flex-col gap-5">
      <SectionHeading id="features-heading" label="Features" title="Everything you need to prepare, nothing you do not" />
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 lg:gap-4">
        {FEATURES.map((f) => (
          <li key={f.title} className="flex flex-col gap-2 rounded-hero bg-white p-5">
            <div className="flex items-center justify-between gap-2">
              <span className={`grid size-10 shrink-0 place-items-center rounded-[0.875rem] ${f.colour}`}>
                <Icon name={f.icon} />
              </span>
              {f.status ? <StatusTag>{f.status}</StatusTag> : null}
            </div>
            <h3 className="mt-1 font-display text-base font-bold">{f.title}</h3>
            <p className="text-13 leading-normal text-muted">{f.text}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}

const STEPS: { title: string; text: string; status?: string }[] = [
  { title: "Pick your exam and subjects", text: "Tell Edumart what you are writing. Your home screen is built around it." },
  { title: "Practise a little every day", text: "Short sets with instant feedback. The questions you miss wait for you to try again." },
  { title: "Sit a mock, then fix what it shows", text: "A full timed mock gives you a score and a list of topics to work on.", status: "Coming soon" },
];

export function HowItWorks() {
  return (
    <section id="how-it-works" aria-labelledby="how-heading" className="scroll-mt-0 bg-white py-10 lg:py-14">
      <div className="page flex flex-col gap-6">
        <SectionHeading id="how-heading" label="How it works" title="Three steps, starting today" />
        <ol className="grid gap-6 lg:grid-cols-3 lg:gap-8">
          {STEPS.map((step, i) => (
            <li key={step.title} className="flex gap-3.5 lg:flex-col lg:gap-3">
              <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-full bg-ink font-display text-base font-bold text-white">
                {i + 1}
              </span>
              <div className="flex flex-col gap-1.5">
                <h3 className="font-display text-base leading-snug font-bold lg:text-17">{step.title}</h3>
                <p className="text-13 leading-normal text-muted lg:text-sm">{step.text}</p>
                {step.status ? <StatusTag>{step.status}</StatusTag> : null}
              </div>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
