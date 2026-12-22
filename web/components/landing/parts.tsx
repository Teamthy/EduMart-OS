import type { ReactNode } from "react";
import { Icon } from "@/components/icons";

type Tone = "onWhite" | "onColour" | "onInk";

const TAG_TONE: Record<Tone, string> = {
  onWhite: "bg-track text-ink",
  onColour: "bg-white text-ink",
  onInk: "bg-notice-tint text-notice",
};

/** Small status pill: "Available", "Coming later", "Coming soon", "Example". Status is always written out. */
export function StatusTag({ children, tone = "onWhite" }: { children: ReactNode; tone?: Tone }) {
  return (
    <span className={`inline-block self-start rounded-full px-2.5 py-1 text-2xs font-bold tracking-[0.04em] whitespace-nowrap uppercase ${TAG_TONE[tone]}`}>
      {children}
    </span>
  );
}

/** The capital-letter label and the h2 that open a section. */
export function SectionHeading({ id, label, title, children, tone = "onWhite", centred = false }: { id: string; label: string; title: string; children?: ReactNode; tone?: Tone; centred?: boolean }) {
  const labelColour = tone === "onInk" ? "text-lavender" : tone === "onColour" ? "text-violet-deep" : "text-violet";
  const textColour = tone === "onInk" ? "text-nav-idle" : tone === "onColour" ? "text-ink-soft" : "text-muted";
  return (
    <div className={`flex flex-col gap-2 ${centred ? "items-center text-center" : ""}`}>
      <p className={`text-xs font-bold tracking-[0.08em] uppercase ${labelColour}`}>{label}</p>
      <h2 id={id} className={`max-w-[34rem] font-display text-22 leading-tight font-bold lg:text-[1.75rem] ${tone === "onInk" ? "text-white" : "text-ink"}`}>
        {title}
      </h2>
      {children ? <p className={`max-w-[34rem] text-sm leading-normal lg:text-15 ${textColour}`}>{children}</p> : null}
    </div>
  );
}

/** A list of short points, each with a tick. */
export function Ticks({ items, tone = "onWhite" }: { items: ReactNode[]; tone?: Tone }) {
  return (
    <ul className={`flex flex-col gap-2 text-sm leading-snug ${tone === "onInk" ? "text-white" : "text-ink"}`}>
      {items.map((item, i) => (
        <li key={i} className="flex items-start gap-2.5">
          <Icon name="check" size={18} strokeWidth={2.5} className={`mt-px ${tone === "onInk" ? "text-mint" : "text-correct"}`} />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

/** Stands where a button will be once the feature exists. Not a link and not a button. */
export function NotYetPill({ children = "Coming later" }: { children?: ReactNode }) {
  return (
    <span className="inline-flex min-h-11 items-center justify-center rounded-full border border-dashed border-ink-mid px-5 text-center text-sm font-semibold text-ink-mid">
      {children}
    </span>
  );
}
