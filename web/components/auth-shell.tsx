import type { ReactNode } from "react";
import { Logo } from "@/components/site-header";

/**
 * Frame for sign-in, sign-up and account setup. Phone: the form alone. Desktop: a brand panel
 * beside a form no wider than 380.
 */
export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="lg:flex lg:min-h-dvh lg:gap-4 lg:p-4">
      <aside className="hidden flex-1 flex-col justify-between gap-6 rounded-[2rem] bg-lavender p-10 lg:flex">
        <Logo />
        <div className="flex flex-col gap-3">
          <p className="font-display text-[2.5rem] leading-tight font-bold">Know what to study next</p>
          <p className="max-w-[26.25rem] text-base leading-normal text-ink-soft">Practise for JAMB and WAEC with every answer explained.</p>
        </div>
        <div aria-hidden className="flex gap-3">
          <span className="size-18 rounded-hero bg-orange" />
          <span className="size-18 rounded-full bg-pink" />
          <span className="size-18 rounded-hero bg-sky" />
        </div>
      </aside>
      <div className="mx-auto w-full max-w-md px-5 pt-6 pb-8 lg:flex lg:max-w-none lg:flex-1 lg:items-center lg:justify-center lg:p-6">
        <div className="w-full lg:max-w-[23.75rem]">
          <header className="lg:hidden">
            <Logo />
          </header>
          <main id="main" className="mt-3 lg:mt-0">
            {children}
          </main>
        </div>
      </div>
    </div>
  );
}
