import { SectionHeading, StatusTag, Ticks } from "./parts";

const DOWNLOADS = [
  { name: "Physics · JAMB 2024", detail: "40 questions", action: "Get 1.4 MB" },
  { name: "Chemistry · all topics", detail: "310 questions", action: "Get 5.8 MB" },
  { name: "Mathematics · JAMB 2023", detail: "40 questions", action: "On this phone", done: true },
];

export function Offline() {
  return (
    <section id="offline" aria-labelledby="offline-heading" className="bg-sky py-10 lg:py-14">
      <div className="page flex flex-col gap-7 lg:flex-row-reverse lg:items-center lg:gap-12">
        <div className="flex flex-col gap-4 lg:flex-1">
          <StatusTag tone="onColour">Coming later</StatusTag>
          <SectionHeading id="offline-heading" label="Offline" title="Made for slow, expensive data" tone="onColour">
            You will see the size before you download anything. Practise offline and your results sync when you are back online.
          </SectionHeading>
          <Ticks
            items={[
              "Pages are small and load fast on a weak signal, today",
              "Offline downloads are planned as part of paid plans",
              "Until then, Edumart needs a connection to load questions",
            ]}
          />
        </div>
        <div className="flex flex-col gap-3 rounded-hero bg-white p-4 lg:flex-1 lg:p-5">
          <div className="flex items-center justify-between gap-2">
            <h3 className="font-display text-base font-bold">Available to download</h3>
            <span className="badge">Example</span>
          </div>
          <ul className="flex flex-col gap-2">
            {DOWNLOADS.map((d) => (
              <li key={d.name} className="flex min-h-14 items-center justify-between gap-3 rounded-row bg-ground px-3.5 py-2">
                <span className="flex min-w-0 flex-col">
                  <span className="text-sm leading-snug font-semibold">{d.name}</span>
                  <span className="text-xs text-muted">{d.detail}</span>
                </span>
                <span className={`shrink-0 rounded-full px-3 py-1.5 text-xs font-bold whitespace-nowrap ${d.done ? "bg-correct-tint text-correct" : "bg-lavender-tint text-violet-deep"}`}>{d.action}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  );
}
