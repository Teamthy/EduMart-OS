"use client";

import { useRouter } from "next/navigation";
import { useCallback, useRef, useState } from "react";
import { unwrap } from "@/lib/api/client";
import type { NextAction } from "@/lib/progress";
import { api } from "@/lib/session";

/**
 * Builds a suggested practice set and opens it. If the set cannot be built (say the bank
 * changed since the suggestion was made) the student lands on the practice builder for that
 * subject instead of on an error.
 */
export function useStartSet() {
  const router = useRouter();
  const [busy, setBusy] = useState<string | null>(null);
  // One id per press, so a retry after a dropped reply returns the set already built.
  const requestIds = useRef(new Map<string, string>());

  const start = useCallback(
    async (key: string, action: Extract<NextAction, { kind: "create" }>) => {
      if (busy) return;
      setBusy(key);
      let id = requestIds.current.get(key);
      if (!id) {
        id = crypto.randomUUID();
        requestIds.current.set(key, id);
      }
      try {
        const set = await unwrap(api.POST("/v1/practice-sets", { body: { ...action.body, clientRequestId: id } }));
        router.push(`/practice/${set.id}`);
      } catch {
        router.push(action.fallback);
      }
    },
    [busy, router],
  );
  return { start, busy };
}
