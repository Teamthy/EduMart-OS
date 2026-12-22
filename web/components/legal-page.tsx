import type { ReactNode } from "react";
import { SiteFooter, SiteHeader } from "@/components/site-header";

export function LegalPage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <SiteHeader />
      <main id="main" className="mx-auto w-full max-w-3xl px-5 pt-4 pb-6">
        <h1 className="title-page">{title}</h1>
        <p className="mt-3 rounded-field bg-notice-tint p-3 text-sm font-semibold text-notice">
          Draft. This page describes how the product works today and has not yet been reviewed by a lawyer.
        </p>
        <div className="mt-4 space-y-3.5 leading-relaxed [&_h2]:mt-6 [&_h2]:font-display [&_h2]:text-17 [&_h2]:font-bold [&_li]:ml-5 [&_li]:list-disc [&_ul]:space-y-1.5">{children}</div>
      </main>
      <SiteFooter />
    </>
  );
}
