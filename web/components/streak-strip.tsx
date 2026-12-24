import { Icon } from "@/components/icons";
import type { Progress } from "@/lib/api/client";
import { describeStreak, weekStrip, type WeekDay } from "@/lib/progress";

const PILL: Record<WeekDay["state"], string> = {
  practised: "bg-lavender text-ink",
  missed: "border border-border text-muted",
  today: "bg-ink text-white",
  "today-done": "bg-ink text-white",
};

/** The streak and the last seven days, today last. */
export function StreakStrip({ streak, activity }: Pick<Progress, "streak" | "activity">) {
  const { title, hint } = describeStreak(streak);
  return (
    <section className="flex flex-col gap-2.5" aria-labelledby="streak-heading" data-testid="streak">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id="streak-heading" className="title-section">
          {title}
        </h2>
        <p className="text-xs text-muted">{hint}</p>
      </div>
      <ol className="flex gap-1.5">
        {weekStrip(activity).map((d, i) => (
          <li key={i} className={`flex h-14.5 min-w-0 flex-1 flex-col items-center justify-center gap-1.5 rounded-full text-xs font-semibold ${PILL[d.state]}`}>
            <span className="sr-only">{d.description}</span>
            <span aria-hidden className="grid size-4 place-items-center">
              {d.state === "practised" || d.state === "today-done" ? <Icon name="check" size={16} strokeWidth={2.5} /> : null}
              {d.state === "today" ? <span className="size-2 rounded-full bg-white" /> : null}
            </span>
            <span aria-hidden>{d.label}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}
