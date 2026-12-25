"use client";

import { useRouter } from "next/navigation";
import { useCallback, useRef, useState } from "react";
import { unwrap } from "@/lib/api/client";
import type { NextAction } from "@/lib/progress";
import { api } from "@/lib/session";
import { usePointsGate } from "@/lib/wallet/use-points-gate";

/**
 * Builds a suggested practice set and opens it, asking first if it costs points (render
 * `dialog`). If the set cannot be built (say the bank changed since the suggestion was made) the
 * student lands on the practice builder for that subject instead of on an error.
 */
export function useStartSet() {
  const router = useRouter();
  const gate = usePointsGate();
  const [busy, setBusy] = useState<string | null>(null);
  // One id per press, so a retry after a dropped reply returns the set already built.
  const requestIds = useRef(new Map<string, string>());

  const startThroughGate = gate.start;
  const start = useCallback(
    async (key: string, action: Extract<NextAction, { kind: "create" }>) => {
      if (busy) return;
      setBusy(key);
      const id = requestIds.current.get(key) ?? crypto.randomUUID();
      requestIds.current.set(key, id);
      try {
        const set = await startThroughGate({
          what: "practice",
          send: (usePoints) => unwrap(api.POST("/v1/practice-sets", { body: { ...action.body, clientRequestId: id, ...(usePoints ? { usePoints } : {}) } })),
        });
        if (set) router.push(`/practice/${set.id}`);
        else setBusy(null);
      } catch {
        router.push(action.fallback);
      }
    },
    [busy, router, startThroughGate],
  );
  return { start, busy, dialog: gate.dialog };
}
