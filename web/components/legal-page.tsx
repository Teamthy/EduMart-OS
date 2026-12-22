import type { ReactNode } from "react";
import { SiteFooter, SiteHeader } from "@/components/site-header";

export function LegalPage({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <SiteHeader />
      <main id="main" className="page py-6">
        <h1 className="text-2xl font-extrabold">{title}</h1>
        <p className="mt-2 rounded-lg bg-brand-50 p-3 text-sm font-semibold text-brand-800">
          Draft. This page describes how the product works today and has not yet been reviewed by a lawyer.
        </p>
        <div className="mt-4 space-y-4 [&_h2]:mt-6 [&_h2]:text-lg [&_h2]:font-bold [&_li]:ml-5 [&_li]:list-disc [&_ul]:space-y-1">{children}</div>
      </main>
      <SiteFooter />
    </>
  );
}
