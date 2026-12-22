// The mock exam countdown. The server owns the deadline; the device only draws the clock. Every
// reply from the server carries its own time, and from that we work out how far the device's
// clock is from the server's. Nothing here reads the clock itself, so it can all be tested.

/** The last five minutes are drawn in the warning style. */
export const WARNING_MS = 5 * 60_000;

/** Spoken to screen-reader users once each, as the countdown passes them. */
const ANNOUNCE_AT: readonly { ms: number; text: string }[] = [
  { ms: 5 * 60_000, text: "5 minutes left." },
  { ms: 60_000, text: "1 minute left." },
];

/**
 * How far the server's clock is ahead of the device's, in milliseconds (negative when behind).
 * The server stamped its time somewhere between the request leaving and the reply arriving, so
 * the middle of that window is the best estimate of the matching moment on the device.
 */
export function clockOffset(serverTime: string, sentAt: number, receivedAt: number): number {
  const server = Date.parse(serverTime);
  if (Number.isNaN(server)) return 0;
  return server - (sentAt + Math.max(receivedAt, sentAt)) / 2;
}

/** Milliseconds left until the deadline, never below zero. `now` is the device's clock. */
export function remainingMs(deadlineAt: string, offset: number, now: number): number {
  const deadline = Date.parse(deadlineAt);
  if (Number.isNaN(deadline)) return 0;
  return Math.max(0, deadline - (now + offset));
}

/** "26:40", "1:42:18". Part of a second still counts as that second, so 0:00 means time is up. */
export function formatCountdown(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = total % 60;
  const ss = String(seconds).padStart(2, "0");
  if (hours > 0) return `${hours}:${String(minutes).padStart(2, "0")}:${ss}`;
  return `${String(minutes).padStart(2, "0")}:${ss}`;
}

export function isWarning(ms: number): boolean {
  return ms <= WARNING_MS;
}

/**
 * What to announce when the countdown moves from `before` to `after`, or null. Only the
 * 5-minute and 1-minute marks are announced; a screen reader must not read every second.
 */
export function announcement(before: number, after: number): string | null {
  let text: string | null = null;
  for (const mark of ANNOUNCE_AT) {
    if (before > mark.ms && after <= mark.ms && after > 0) text = mark.text;
  }
  return text;
}

/** "1 h 12 min", "26 min 40 s", "45 s": the time an exam took. */
export function formatTimeUsed(seconds: number): string {
  const total = Math.max(0, Math.round(seconds));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  const parts: string[] = [];
  if (hours > 0) parts.push(`${hours} h`);
  if (minutes > 0) parts.push(`${minutes} min`);
  if (secs > 0 && hours === 0) parts.push(`${secs} s`);
  return parts.length > 0 ? parts.join(" ") : "0 s";
}

/** "2 hours", "26 min 40 s": an exam's length, exact where it is not a whole number of minutes. */
export function formatLength(seconds: number): string {
  if (seconds % 60 === 0) {
    const minutes = seconds / 60;
    if (minutes % 60 === 0 && minutes > 0) return `${minutes / 60} ${minutes === 60 ? "hour" : "hours"}`;
    if (minutes > 60) return `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
    return `${minutes} ${minutes === 1 ? "minute" : "minutes"}`;
  }
  return formatTimeUsed(seconds);
}
