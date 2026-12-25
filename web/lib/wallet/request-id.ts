/**
 * One request id for one attempt. The API answers a repeated id with what the first request
 * made, so a double tap, or a retry after a lost reply, never pays or builds twice. The same
 * thing asked for again keeps its id; something different, or `clear` once the attempt is over,
 * starts a new one.
 */
export function requestIds(newId: () => string = () => crypto.randomUUID()) {
  let current: { key: string; id: string } | null = null;
  return {
    idFor(key: string): string {
      if (current?.key !== key) current = { key, id: newId() };
      return current.id;
    },
    clear() {
      current = null;
    },
  };
}

export type RequestIds = ReturnType<typeof requestIds>;
