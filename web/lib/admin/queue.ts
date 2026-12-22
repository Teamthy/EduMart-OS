/**
 * The question to open after the current one has been dealt with: the one that followed it in
 * the queue as it was, else the one before it, else none (the queue is finished).
 */
export function nextInQueue(queue: readonly string[], current: string): string | undefined {
  const at = queue.indexOf(current);
  if (at === -1) return queue[0];
  return queue[at + 1] ?? queue.slice(0, at).at(-1);
}
