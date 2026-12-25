"use client";

import { useCallback, useRef, useState, type ReactNode } from "react";
import type { PointsChoice, PointsDialog as PointsDialogComponent } from "@/components/wallet/points-dialog";
import { ApiError } from "@/lib/api/client";
import { askFromRefusal, sameAsk, type PointsAsk, type What } from "./cost";

type Request<T> = {
  what: What;
  /**
   * Sends the request. The same request id must be used every time it is called. The fields given
   * hold the student's agreement: empty, or permission to spend up to what the button named.
   */
  send: (agreed: Agreement) => Promise<T>;
  /** Something to ask before the first request, and how to look again just before paying. */
  before?: PointsAsk | null;
  lookAgain?: () => Promise<PointsAsk | null>;
};

export type Agreement = { usePoints?: true; maxPoints?: number };

type Shown = { ask: PointsAsk; problem?: string; working?: PointsChoice };

const CHANGED = "The price changed while this was open. Please look again.";

/**
 * The one way anything that may cost points is started. The request goes out without permission
 * to spend; if the API answers that it costs points, the student is asked, and only a tap on the
 * button that names the points sends it again with permission. `start` gives null when the
 * student decides against it. Render `dialog` somewhere in the page.
 */
export function usePointsGate(): { start: <T>(request: Request<T>) => Promise<T | null>; dialog: ReactNode } {
  const [shown, setShown] = useState<Shown | null>(null);
  // The dialog is downloaded only when there is something to ask.
  const [Dialog, setDialog] = useState<typeof PointsDialogComponent | null>(null);
  const answer = useRef<((choice: PointsChoice) => void) | null>(null);

  const start = useCallback(async <T,>({ what, send, before, lookAgain }: Request<T>): Promise<T | null> => {
    const opener = document.activeElement;
    let ask = before ?? null;
    let problem: string | undefined;
    const close = () => {
      setShown(null);
      // The button that was pressed was disabled meanwhile, so focus has to be handed back.
      requestAnimationFrame(() => opener instanceof HTMLElement && opener.focus());
    };

    for (;;) {
      let usePoints = false;
      if (ask) {
        const { PointsDialog } = await import("@/components/wallet/points-dialog").catch(() => {
          throw new ApiError(0, undefined);
        });
        setDialog(() => PointsDialog);
        const current = { ask, problem };
        setShown(current);
        const choice = await new Promise<PointsChoice>((resolve) => (answer.current = resolve));
        answer.current = null;
        if (choice === "cancel") {
          close();
          return null;
        }
        setShown({ ask, working: choice });
        usePoints = choice === "points";
        // The price of a partly free set was worked out here, not by the API, so it is checked
        // once more: the API would charge what is true now, not what the button said.
        if (usePoints && ask.choice && lookAgain) {
          let now: PointsAsk | null;
          try {
            now = await lookAgain();
          } catch (err) {
            problem = err instanceof Error ? err.message : "Something went wrong.";
            continue;
          }
          if (!sameAsk(ask, now)) {
            if (now) {
              ask = now;
              problem = CHANGED;
              continue;
            }
            usePoints = false;
          }
        }
      }
      try {
        return await send(usePoints && ask ? { usePoints: true, maxPoints: ask.cost } : {});
      } catch (err) {
        const refusal = askFromRefusal(err, what);
        if (refusal) {
          // Refused though the student agreed to a price: it went up in between.
          const moved = usePoints && err instanceof ApiError && err.code === "points_required";
          const partly = moved && ask?.choice && lookAgain ? await lookAgain().catch(() => null) : null;
          ask = partly ?? refusal;
          problem = moved ? CHANGED : undefined;
          continue;
        }
        // A reply that never came: the student may try the same thing again from the dialog.
        if (ask && err instanceof ApiError && (err.code === "network" || err.status >= 500)) {
          problem = err.message;
          continue;
        }
        if (ask) close();
        throw err;
      }
    }
  }, []);

  const dialog = shown && Dialog ? <Dialog {...shown} onChoose={(choice) => answer.current?.(choice)} /> : null;
  return { start, dialog };
}
