/** The lifetimes of a grant of another repo: each has an end (ADR-022). */
export const shareLifetimes = ["5m", "15m", "1h", "stop"] as const;

/** One read-only grant of the plan: the container of to reads the repo from. */
export interface ShareStep<T> {
  from: T;
  to: T;
}

/**
 * Returns the grants that share the repo with the targets: each target
 * reads the repo, and with both, the repo also reads each target.
 */
export function sharePlan<T>(repo: T, targets: T[], both: boolean): ShareStep<T>[] {
  const out: ShareStep<T>[] = targets.map((t) => ({ from: repo, to: t }));
  if (both) {
    out.push(...targets.map((t) => ({ from: t, to: repo })));
  }
  return out;
}
