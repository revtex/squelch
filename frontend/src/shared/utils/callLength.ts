/**
 * A Call's length as a clock, "0:05" or "12:41". A Call's duration is stored and sent in
 * milliseconds; this rounds to the nearest second.
 */
export function formatCallLength(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
