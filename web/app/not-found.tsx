import Link from "next/link";

export default function NotFound() {
  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-md flex-col px-5 pb-5">
      <div className="flex flex-1 flex-col items-center justify-center gap-3.5 px-1 text-center">
        <p aria-hidden className="font-display text-7xl leading-none font-bold text-violet">
          404
        </p>
        <h1 className="title-page">Page not found</h1>
        <p className="text-15 text-muted">That page does not exist or has moved.</p>
      </div>
      <Link href="/" className="btn-primary">
        Go to the home page
      </Link>
    </main>
  );
}
