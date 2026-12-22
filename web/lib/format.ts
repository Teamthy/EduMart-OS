/** "2 hours", "1 hour 30 minutes", "50 minutes". */
export function formatDuration(seconds: number): string {
  const totalMinutes = Math.round(seconds / 60);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  const parts: string[] = [];
  if (hours > 0) parts.push(`${hours} ${hours === 1 ? "hour" : "hours"}`);
  if (minutes > 0 || hours === 0) parts.push(`${minutes} ${minutes === 1 ? "minute" : "minutes"}`);
  return parts.join(" ");
}

/** The exam years a student can pick: this year and the next three. */
export function examYearOptions(now: Date = new Date()): number[] {
  const year = now.getFullYear();
  return [year, year + 1, year + 2, year + 3];
}

/** A score as the student reads it: whole where it is whole, otherwise to two places at most. */
export function formatScore(value: number): string {
  return String(Math.round(value * 100) / 100);
}
