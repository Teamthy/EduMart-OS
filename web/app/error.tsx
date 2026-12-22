"use client";

export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <main id="main" className="page py-12" role="alert">
      <h1 className="text-2xl font-extrabold">Something went wrong</h1>
      <p className="mt-2 text-muted">Check your connection and try again.</p>
      <button type="button" className="btn-primary mt-5" onClick={reset}>
        Try again
      </button>
    </main>
  );
}
