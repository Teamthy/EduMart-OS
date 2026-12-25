"use client";

import { useEffect, useMemo, useState } from "react";
import { PracticePlayer, type AnswerSource } from "@/components/practice-player";
import type { PracticeSet } from "@/lib/api/client";
import { isExpired, toSet, withAnswer, type DownloadContent } from "@/lib/offline/record";
import { change, get, unseal } from "@/lib/offline/store";
import { syncNow } from "@/lib/offline/sync";

/** Practises a downloaded set. Every answer is marked and saved on the phone, then sent when it can be. */
export function OfflinePlayer({ id, userId, onExit }: { id: string; userId: string; onExit: () => void }) {
  const [state, setState] = useState<{ content: DownloadContent; set: PracticeSet } | "loading" | "gone">("loading");

  useEffect(() => {
    let cancelled = false;
    (async () => {
      const record = await get(id);
      if (!record?.sealed || record.userId !== userId || isExpired(record, Date.now())) return "gone" as const;
      const content = await unseal(record.sealed);
      return { content, set: toSet(content, record) };
    })()
      .catch(() => "gone" as const)
      .then((next) => !cancelled && setState(next));
    return () => {
      cancelled = true;
    };
  }, [id, userId]);

  const content = typeof state === "string" ? null : state.content;
  const source = useMemo<AnswerSource | null>(() => {
    if (!content) return null;
    // Sent in the background. If there is no connection it waits; nothing here depends on it.
    const send = () => void syncNow(userId).catch(() => undefined);
    return {
      answer: async (questionId, optionId, timeSpentMs) => {
        const record = await change(id, (r) => withAnswer(r, { questionId, optionId, timeSpentMs: Math.round(timeSpentMs), answeredAt: new Date().toISOString() }));
        if (!record) throw new Error("This set is no longer on this phone.");
        const set = toSet(content, record);
        const result = set.questions.find((q) => q.id === questionId)?.result;
        if (!result) throw new Error("That answer could not be saved.");
        return { questionId, result, answeredCount: set.answeredCount, correctCount: set.correctCount, questionCount: set.questionCount };
      },
      finish: async () => {
        const record = await change(id, (r) => ({ ...r, finished: true }));
        if (!record) throw new Error("This set is no longer on this phone.");
        send();
        return toSet(content, record);
      },
    };
  }, [content, id, userId]);

  if (state === "loading") {
    return (
      <p className="page flex items-center gap-3 py-10 text-muted" role="status">
        <span aria-hidden className="spinner" />
        Loading your questions…
      </p>
    );
  }
  if (state === "gone" || !source) {
    return (
      <main id="main" className="mx-auto w-full max-w-md px-5 py-10">
        <p className="text-15 font-semibold">This set is no longer on this phone.</p>
        <button type="button" className="btn-primary mt-4" onClick={onExit}>Back to offline practice</button>
      </main>
    );
  }
  return <PracticePlayer initial={state.set} signedIn offline={{ ...source, onExit }} />;
}
