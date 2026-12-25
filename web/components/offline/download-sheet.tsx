"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { formatPoints } from "@/lib/format";
import { keep } from "@/lib/offline/download";
import { countChoices, estimateFor, formatBytes, titleOf, type DownloadOption } from "@/lib/offline/record";
import { canStore } from "@/lib/offline/store";
import { APP_BYTES, appSaved, saveApp } from "@/lib/offline/worker";
import { api } from "@/lib/session";
import { askBeforeSet } from "@/lib/wallet/cost";
import { requestIds } from "@/lib/wallet/request-id";
import { useAllowance } from "@/lib/wallet/use-allowance";
import { usePointsGate } from "@/lib/wallet/use-points-gate";

/** A sheet that rises from the bottom of a phone and sits in the middle of anything wider. */
function Sheet({ labelledBy, busy, onClose, children }: { labelledBy: string; busy: boolean; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
  });
  return (
    <dialog
      ref={ref}
      aria-labelledby={labelledBy}
      onCancel={(event) => {
        event.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(event) => {
        if (event.target === ref.current && !busy) onClose();
      }}
      className="mx-auto mt-auto mb-0 w-full max-w-full rounded-t-[1.75rem] bg-white p-0 text-ink backdrop:bg-ink/55 sm:mb-auto sm:max-w-md sm:rounded-[1.75rem]"
    >
      <div className="flex flex-col gap-3.5 px-5 pt-6 pb-[max(1rem,env(safe-area-inset-bottom))]">{children}</div>
    </dialog>
  );
}

export function ConfirmDialog({ title, confirmLabel, onConfirm, onCancel, children }: { title: string; confirmLabel: string; onConfirm: () => Promise<void>; onCancel: () => void; children: ReactNode }) {
  const id = useId();
  const [busy, setBusy] = useState(false);
  return (
    <Sheet labelledBy={id} busy={busy} onClose={onCancel}>
      <h2 id={id} className="font-display text-xl leading-tight font-bold">{title}</h2>
      <p className="text-sm text-ink-soft">{children}</p>
      <button
        type="button"
        className="btn-primary"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          void onConfirm();
        }}
      >
        {confirmLabel}
      </button>
      <button type="button" className="btn-ghost" disabled={busy} onClick={onCancel}>Cancel</button>
    </Sheet>
  );
}

function connectionName(): string | null {
  const type = (navigator as Navigator & { connection?: { type?: string } }).connection?.type;
  if (type === "wifi") return "Wi-Fi";
  if (type === "cellular") return "Mobile data";
  return null;
}

/** What a download holds, how big it is and what it costs, before anything is fetched. */
export function DownloadSheet({ option, maxQuestions, lifetimeDays, userId, onClose, onDone }: { option: DownloadOption; maxQuestions: number; lifetimeDays: number; userId: string; onClose: () => void; onDone: () => void }) {
  const id = useId();
  const choices = countChoices(option.questionCount, maxQuestions);
  // A year's paper is taken whole; from a whole subject, a day's worth unless more is chosen.
  const [count, setCount] = useState(option.year || !choices.includes(20) ? choices[choices.length - 1]! : 20);
  const [room, setRoom] = useState<number | null>(null);
  const [needsApp, setNeedsApp] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { allowance, refresh } = useAllowance();
  const { start, dialog } = usePointsGate();
  const ids = useRef(requestIds());

  useEffect(() => {
    void appSaved().then((saved) => setNeedsApp(!saved));
    void navigator.storage?.estimate?.().then((e) => e.quota !== undefined && setRoom(e.quota - (e.usage ?? 0)), () => undefined);
  }, []);

  const size = estimateFor(option, count);
  const connection = connectionName();
  const extra = allowance && !allowance.wallet.staff ? Math.max(0, count - allowance.wallet.freeQuestionsLeftToday) : 0;
  const cost = allowance ? extra * allowance.pricing.pointsPerExtraQuestion : null;
  const facts: [string, string][] = [["Download size", `About ${formatBytes(size)}`]];
  if (needsApp) facts.push(["Edumart itself, first time only", `Up to ${formatBytes(APP_BYTES)}`]);
  if (cost !== null) facts.push(["Cost", cost === 0 ? "Free" : formatPoints(cost)]);
  if (connection) facts.push(["Connection", connection]);
  if (room !== null) facts.push(["Space for Edumart", formatBytes(room)]);

  async function download() {
    setBusy(true);
    setError(null);
    let made = false;
    try {
      if (!(await canStore())) throw new Error("This browser cannot keep sets for offline use. Try Chrome, and not a private window. Nothing was charged.");
      if (room !== null && room < size * 2) throw new Error("There is not enough space on this phone. Nothing was charged.");
      const wanted = { examCode: option.examCode, subjectSlug: option.subjectSlug, year: option.year, count };
      const clientRequestId = ids.current.idFor(JSON.stringify(wanted));
      const content = await start({
        what: "practice",
        before: allowance ? askBeforeSet(allowance.wallet, allowance.pricing, count) : null,
        lookAgain: async () => {
          const now = await refresh();
          return askBeforeSet(now.wallet, now.pricing, count);
        },
        send: (agreed) => unwrap(api.POST("/v1/downloads", { body: { ...wanted, clientRequestId, ...agreed } })),
      });
      if (content) {
        made = true;
        await keep(userId, content);
        window.localStorage.setItem("edumart-offline", "1");
        // Without the app saved too, the set could not be opened offline.
        if (!(await saveApp())) {
          setError("The set is saved, but Edumart itself could not be, so it will not open without a connection yet. Open this page again later to finish.");
          setBusy(false);
          return;
        }
        onDone();
        return;
      }
    } catch (err) {
      const field = err instanceof ApiError ? Object.values(err.fields)[0] : undefined;
      const message = field ?? (err instanceof Error ? err.message : "Something went wrong.");
      // Past this point it is the student's: the page offers it again at no cost.
      setError(made ? `The download did not finish. Press the button to try again; you will not pay twice. (${message})` : message);
    }
    setBusy(false);
  }

  return (
    <Sheet labelledBy={id} busy={busy} onClose={onClose}>
      <h2 id={id} className="font-display text-xl leading-tight font-bold">Download {titleOf(option)}?</h2>
      {choices.length > 1 ? (
        <fieldset disabled={busy}>
          <legend className="label">How many questions?</legend>
          <div className="flex gap-1 rounded-full bg-track p-1">
            {choices.map((n, i) => (
              <button key={n} type="button" aria-pressed={count === n} onClick={() => setCount(n)} className={`min-h-12 flex-1 rounded-full px-1 text-13 font-semibold ${count === n ? "bg-ink text-white" : "text-ink-mid"}`}>
                {i === choices.length - 1 && n === option.questionCount ? `All ${n}` : n}
              </button>
            ))}
          </div>
        </fieldset>
      ) : null}
      <dl className="rounded-row bg-ground px-4 text-sm" data-testid="download-facts">
        {facts.map(([label, value]) => (
          <div key={label} className="flex min-h-11.5 items-center justify-between gap-3 border-b border-line last:border-b-0">
            <dt className="text-muted">{label}</dt>
            <dd className="text-right font-bold">{value}</dd>
          </div>
        ))}
      </dl>
      <p className="text-13 text-ink-soft">Offline sets are for practice. They are stored encrypted and removed after {lifetimeDays} days.</p>
      {error ? <p role="alert" className="alert-error">{error}</p> : null}
      <button type="button" className="btn-primary" disabled={busy} onClick={() => void download()}>{busy ? "Downloading…" : `Download ${formatBytes(size)}`}</button>
      <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>Cancel</button>
      {dialog}
    </Sheet>
  );
}
