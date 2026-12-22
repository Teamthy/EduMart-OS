import Link from "next/link";
import { Logo } from "@/components/site-header";

const SECTION_LINKS = [
  { href: "#features", label: "Features" },
  { href: "#subjects", label: "Subjects" },
  { href: "#for-classes", label: "For schools" },
  { href: "#plans", label: "Plans" },
  { href: "#questions", label: "Questions" },
];

const NAV_LINK = "inline-flex min-h-11 items-center rounded-full px-2 text-sm font-semibold text-ink lg:px-3";

/** Top menu of the visitor home page. The section links are left out on phones. */
export function LandingHeader() {
  return (
    <header>
      <div className="page flex flex-wrap items-center justify-between gap-x-2 pt-2 lg:pt-4">
        <Logo />
        <div className="flex items-center gap-1">
          <nav aria-label="On this page" className="hidden items-center gap-1 lg:flex">
            {SECTION_LINKS.map((l) => (
              <a key={l.href} href={l.href} className={NAV_LINK}>
                {l.label}
              </a>
            ))}
          </nav>
          <nav aria-label="Account" className="flex items-center gap-1">
            <Link href="/sign-in" className={NAV_LINK}>
              Sign in
            </Link>
            <Link href="/sign-up" className="btn-primary btn-sm px-3.5! lg:px-[1.125rem]!">
              Create account
            </Link>
          </nav>
        </div>
      </div>
    </header>
  );
}

const FOOTER_COLUMNS: { title: string; links: { href: string; label: string }[] }[] = [
  {
    title: "Product",
    links: [
      { href: "#features", label: "Features" },
      { href: "#subjects", label: "Subjects" },
      { href: "#plans", label: "Plans" },
    ],
  },
  {
    title: "For classes",
    links: [
      { href: "#for-classes", label: "Teachers" },
      { href: "#for-classes", label: "Schools" },
    ],
  },
  { title: "Help", links: [{ href: "#questions", label: "Questions" }] },
  {
    title: "Legal",
    links: [
      { href: "/privacy", label: "Privacy Policy" },
      { href: "/terms", label: "Terms" },
    ],
  },
];

const FOOTER_LINK = "inline-flex min-h-11 items-center text-sm text-nav-idle underline-offset-4 hover:underline";

export function LandingFooter() {
  return (
    <footer className="bg-ink text-white">
      <div className="page flex flex-col gap-8 pt-10 pb-6 lg:pt-12">
        <div className="grid grid-cols-2 gap-x-4 gap-y-7 lg:grid-cols-[2fr_1fr_1fr_1fr_1fr]">
          <div className="col-span-2 flex flex-col gap-2 lg:col-span-1">
            <p className="font-display text-xl font-bold">Edumart</p>
            <p className="max-w-[17rem] text-sm leading-normal text-nav-idle">Exam practice for Nigerian students, built for the phones and data they have.</p>
          </div>
          {FOOTER_COLUMNS.map((col) => (
            <nav key={col.title} aria-label={col.title} className="flex flex-col">
              <h2 className="mb-1 text-13 font-bold text-white">{col.title}</h2>
              <ul>
                {col.links.map((l) => (
                  <li key={l.label}>
                    {l.href.startsWith("#") ? (
                      <a href={l.href} className={FOOTER_LINK}>
                        {l.label}
                      </a>
                    ) : (
                      <Link href={l.href} className={FOOTER_LINK}>
                        {l.label}
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            </nav>
          ))}
        </div>
        <p className="border-t border-white/20 pt-5 text-13 leading-normal text-nav-idle">
          © 2026 Edumart. JAMB, WAEC and NECO are named to describe the exams; Edumart is not affiliated with them.
        </p>
      </div>
    </footer>
  );
}
