/** Returns host:port, with * for any port. */
export function target(host: string, port: number): string {
  return `${host}:${port === 0 ? "*" : port}`;
}

/** Returns the whole seconds from now until deadline, not below 0. */
export function remaining(deadline: string, now: number): number {
  return Math.max(0, Math.ceil((Date.parse(deadline) - now) / 1000));
}

/** Describes the end of a rule or a grant. */
export function endText(r: { until?: string; until_stop?: boolean }, now: number): string {
  if (r.until_stop) {
    return "until the container stops";
  }
  if (!r.until) {
    return "no end";
  }
  const s = Math.ceil((Date.parse(r.until) - now) / 1000);
  if (s <= 0) {
    return "ended";
  }
  if (s < 60) {
    return `ends in ${s} s`;
  }
  const min = Math.ceil(s / 60);
  if (min < 60) {
    return `ends in ${min} min`;
  }
  const h = Math.floor(min / 60);
  return min % 60 === 0 ? `ends in ${h} h` : `ends in ${h} h ${min % 60} min`;
}
