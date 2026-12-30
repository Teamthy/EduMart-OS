import Link from "next/link";
import { WRAP, Wordmark } from "./parts";

const SECTION_LINKS = [
  { href: "#features", label: "Features" },
  { href: "#subjects", label: "Subjects" },
  { href: "#for-classes", label: "For schools" },
  { href: "#plans", label: "Prices" },
];

const NAV_LINK = "inline-flex min-h-11 items-center rounded-full px-3 text-sm font-semibold whitespace-nowrap text-ink";

/** Top menu of the visitor home page, drawn on the hero's colour. The section links are left out on phones. */
export function LandingHeader() {
  return (
    <header className="bg-lavender">
      <div className={`${WRAP} flex items-center justify-between gap-1 pt-2 lg:pt-4`}>
        <Wordmark />
        <div className="flex items-center gap-1">
          <nav aria-label="On this page" className="hidden items-center lg:flex">
            {SECTION_LINKS.map((l) => (
              <a key={l.href} href={l.href} className={NAV_LINK}>
                {l.label}
              </a>
            ))}
          </nav>
          <nav aria-label="Account" className="flex items-center gap-1">
            {/* Phones have room for it because the section links are hidden; wide screens follow the design. */}
            <Link href="/sign-up" className={`${NAV_LINK} px-1.5! text-13! lg:hidden`}>
              Create account
            </Link>
            <Link href="/sign-in" className="inline-flex min-h-11 items-center rounded-full bg-white px-3.5 text-sm font-semibold whitespace-nowrap text-ink lg:px-5">
              Sign in
            </Link>
          </nav>
        </div>
      </div>
    </header>
  );
}

const FOOTER_LINKS = [
  { href: "#plans", label: "Prices" },
  { href: "#for-classes", label: "For schools" },
  { href: "#questions", label: "Questions" },
  { href: "/privacy", label: "Privacy" },
  { href: "/terms", label: "Terms" },
];

const FOOTER_LINK = "inline-flex min-h-11 items-center text-sm font-semibold text-white underline-offset-4 hover:underline";

export function LandingFooter() {
  return (
    <footer className="bg-ink text-white">
      <div className={`${WRAP} flex flex-col gap-4 pt-10 pb-8 lg:pt-12`}>
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <Wordmark onInk />
          <nav aria-label="Footer">
            <ul className="flex flex-wrap gap-x-5">
              {FOOTER_LINKS.map((l) => (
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
        </div>
        <p className="border-t border-white/20 pt-5 text-13 leading-normal text-nav-idle">
          © 2026 Edumart. JAMB, WAEC and NECO are named to describe the exams; Edumart is not affiliated with them.
        </p>
      </div>
    </footer>
  );
}
