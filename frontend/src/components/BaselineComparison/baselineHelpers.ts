export function parseDurationMs(dur: string): number {
  if (!dur) return 0;
  if (dur.includes(':')) {
    const parts = dur.split(':').map(Number);
    const h = parts[0] || 0;
    const m = parts[1] || 0;
    const s = parts[2] || 0;
    return ((h * 60 + m) * 60 + s) * 1000;
  }
  let ms = 0;
  const hMatch = dur.match(/(\d+)h/);
  const mMatch = dur.match(/(\d+)m/);
  const sMatch = dur.match(/(\d+)s/);
  if (hMatch) ms += parseInt(hMatch[1], 10) * 3600 * 1000;
  if (mMatch) ms += parseInt(mMatch[1], 10) * 60 * 1000;
  if (sMatch) ms += parseInt(sMatch[1], 10) * 1000;
  return ms;
}

export function isObservationOffHours(
  observedAt: string,
  normalActivity?: { start: string; end: string }[],
): boolean {
  if (!normalActivity || normalActivity.length === 0) return false;
  const d = new Date(observedAt);
  if (isNaN(d.getTime())) return false;
  const timeOfDayMs =
    (d.getUTCHours() * 3600 + d.getUTCMinutes() * 60 + d.getUTCSeconds()) *
      1000 +
    d.getUTCMilliseconds();

  const allowed = normalActivity.some((w) => {
    const startMs = parseDurationMs(w.start);
    const endMs = parseDurationMs(w.end);
    if (startMs <= endMs) {
      return timeOfDayMs >= startMs && timeOfDayMs < endMs;
    }
    return timeOfDayMs >= startMs || timeOfDayMs < endMs;
  });
  return !allowed;
}
