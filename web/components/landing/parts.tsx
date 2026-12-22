import Link from "next/link";
import type { ReactNode } from "react";
import { Icon } from "@/components/icons";

/** The width of every section of the visitor home page: a little wider than the app's `page`. */
export const WRAP = "mx-auto w-full max-w-[75rem] px-5 lg:px-8";

/** Vertical space inside a full-width band. */
export const BAND = "py-12 lg:py-24";

const H2 = "font-display text-[2rem] leading-[1.08] font-bold tracking-[-0.02em] lg:text-[3.25rem]";

/** The large heading that opens a section. */
export function SectionTitle({ id, children, className = "" }: { id: string; children: ReactNode; className?: string }) {
  return (
    <h2 id={id} className={`${H2} ${className}`}>
      {children}
    </h2>
  );
}

/** Small status pill on a coloured or white block: "Available", "Coming later", "Example". Status is always written out. */
export function StatusTag({ children, tone = "white" }: { children: ReactNode; tone?: "white" | "grey" }) {
  return (
    <span className={`inline-block self-start rounded-full px-2.5 py-1 text-2xs leading-none font-bold tracking-normal whitespace-nowrap text-ink normal-case ${tone === "white" ? "bg-white" : "bg-track"}`}>
      {children}
    </span>
  );
}

/** The Edumart mark: four small squares. `last` colours the fourth one, which must stand out from the background. */
export function Mark({ size = "size-7", last = "bg-ink" }: { size?: string; last?: string }) {
  return (
    <span aria-hidden className={`grid shrink-0 grid-cols-2 gap-[12%] ${size}`}>
      <span className="rounded-[35%] bg-orange" />
      <span className="rounded-[35%] bg-pink" />
      <span className="rounded-[35%] bg-sky" />
      <span className={`rounded-[35%] ${last}`} />
    </span>
  );
}

export function Wordmark({ onInk = false }: { onInk?: boolean }) {
  return (
    <Link href="/" aria-label="Edumart" className={`inline-flex min-h-11 items-center gap-2 font-display text-xl font-bold tracking-[-0.01em] ${onInk ? "text-white" : "text-ink"}`}>
      <Mark last={onInk ? "bg-white" : "bg-ink"} />
      edumart
    </Link>
  );
}

/** The main call to action: an ink pill with a mint arrow circle at its right end. */
export function StartButton({ href, className = "" }: { href: string; className?: string }) {
  return (
    <Link
      href={href}
      prefetch={false}
      className={`inline-flex min-h-14 w-full items-center justify-between gap-6 rounded-full bg-ink py-1.5 pr-1.5 pl-6 text-base font-semibold text-white no-underline active:bg-ink-soft sm:min-w-[22rem] ${className}`}
    >
      Start practising
      <span aria-hidden className="grid size-11 shrink-0 place-items-center rounded-full bg-mint text-ink">
        <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth={2.25} strokeLinecap="round" strokeLinejoin="round">
          <path d="M5 12h14M13 6l6 6-6 6" />
        </svg>
      </span>
    </Link>
  );
}

/** Short points, each with a tick in a round badge. `badges` gives one background class per point, in turn. */
export function RoundTicks({ items, badges, onInk = false }: { items: string[]; badges: string[]; onInk?: boolean }) {
  return (
    <ul className={`flex flex-col gap-3.5 text-base leading-snug font-semibold lg:text-17 ${onInk ? "text-white" : "text-ink"}`}>
      {items.map((item, i) => (
        <li key={item} className="flex items-start gap-3">
          <span className={`grid size-6 shrink-0 place-items-center rounded-full text-ink ${badges[i % badges.length]}`}>
            <Icon name="check" size={14} strokeWidth={3} />
          </span>
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

/** Plain ticked list, used inside the plan cards. */
export function Ticks({ items }: { items: string[] }) {
  return (
    <ul className="flex flex-col gap-2 text-sm leading-snug text-ink">
      {items.map((item) => (
        <li key={item} className="flex items-start gap-2.5">
          <Icon name="check" size={16} strokeWidth={2.5} className="mt-0.5" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}
