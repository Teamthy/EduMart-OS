"use client";

import { Icon } from "@/components/icons";

export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-md flex-col px-5 pb-5" role="alert">
      <div className="flex flex-1 flex-col items-center justify-center gap-3.5 text-center">
        <span className="grid size-18 place-items-center rounded-full bg-wrong-tint text-wrong">
          <Icon name="warning" size={36} />
        </span>
        <h1 className="title-page">Something went wrong</h1>
        <p className="text-15 text-muted">Check your connection and try again.</p>
      </div>
      <button type="button" className="btn-primary" onClick={reset}>
        Try again
      </button>
    </main>
  );
}
