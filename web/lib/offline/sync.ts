import { unwrap } from "@/lib/api/client";
import { api } from "@/lib/session";
import { hasUnsent, markSent, nextPart, waiting } from "./record";
import { change, get, listFor } from "./store";

let running: Promise<void> | null = null;

async function send(userId: string): Promise<void> {
  for (const { id } of (await listFor(userId)).filter(hasUnsent)) {
    for (;;) {
      const record = await get(id);
      const part = record ? nextPart(record) : null;
      if (!part) break;
      const { data } = await unwrap(api.POST("/v1/sync/attempts", { body: { attempts: [part] } }));
      if (data[0]?.outcome !== "saved") {
        // The server no longer knows this download, so there is nothing to send it to.
        await change(id, () => null);
        break;
      }
      // Questions already removed were kept only for their answers, which have now arrived.
      const after = await change(id, (r) => {
        const sent = markSent(r, part);
        return sent.sealed || hasUnsent(sent) ? sent : null;
      });
      if (!after) break;
    }
  }
}

/**
 * Sends everything this student did offline. Safe to call at any time: a second call joins the
 * first, and the server ignores what it already has. Fails if the server cannot be reached.
 */
export function syncNow(userId: string): Promise<void> {
  running ??= send(userId).finally(() => (running = null));
  return running;
}

/** How many answers are still only on this phone. */
export async function waitingCount(userId: string): Promise<number> {
  return (await listFor(userId)).reduce((n, r) => n + waiting(r), 0);
}
