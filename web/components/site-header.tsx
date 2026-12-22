import Link from "next/link";

export function Logo() {
  return (
    <Link href="/" className="inline-flex min-h-11 items-center font-display text-xl font-bold text-ink lg:text-22">
      Edumart
    </Link>
  );
}

const NAV_LINK = "inline-flex min-h-11 items-center rounded-full px-3 text-sm font-semibold text-ink";

export function SiteHeader() {
  return (
    <header>
      <div className="page flex items-center justify-between gap-2 pt-2 pr-3 lg:pt-4 lg:pr-6">
        <Logo />
        <nav aria-label="Account" className="flex items-center gap-1">
          <Link href="/sign-in" className={NAV_LINK}>
            Sign in
          </Link>
          <Link href="/sign-up" className="btn-primary btn-sm hidden lg:inline-flex">
            Create account
          </Link>
        </nav>
      </div>
    </header>
  );
}

export function SiteFooter() {
  return (
    <footer className="mt-10">
      <div className="page flex flex-wrap items-center justify-center gap-x-2 pb-3 text-13 text-muted lg:justify-between lg:border-t lg:border-line lg:pt-3">
        <span className="px-2">© Edumart</span>
        <span className="flex gap-2">
          <Link href="/privacy" className="inline-flex min-h-11 items-center px-2 text-muted">
            Privacy
          </Link>
          <Link href="/terms" className="inline-flex min-h-11 items-center px-2 text-muted">
            Terms
          </Link>
        </span>
      </div>
    </footer>
  );
}
