import Link from "next/link";

export function Logo() {
  return (
    <Link href="/" className="inline-flex min-h-12 items-center gap-2 text-lg font-bold text-ink">
      <span aria-hidden className="grid size-8 place-items-center rounded-xl bg-ink text-base text-lilac">
        E
      </span>
      Edumart
    </Link>
  );
}

export function SiteHeader() {
  return (
    <header>
      <div className="page flex items-center justify-between py-1">
        <Logo />
        <nav aria-label="Account" className="flex items-center gap-1">
          <Link href="/sign-in" className="inline-flex min-h-12 items-center rounded-xl px-3 font-semibold text-ink underline">
            Sign in
          </Link>
        </nav>
      </div>
    </header>
  );
}

export function SiteFooter() {
  return (
    <footer className="mt-12 border-t border-line bg-white">
      <div className="page flex flex-wrap gap-x-6 gap-y-1 py-5 text-sm text-muted">
        <span>© Edumart</span>
        <Link href="/privacy" className="inline-flex min-h-12 items-center underline">
          Privacy
        </Link>
        <Link href="/terms" className="inline-flex min-h-12 items-center underline">
          Terms
        </Link>
      </div>
    </footer>
  );
}
