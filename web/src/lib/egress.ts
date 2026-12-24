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

/** The repo of a rule for all repos (ADR-027). */
export const allRepos = "*";

/** The lifetimes of a rule for all repos: it has no container whose stop ends it. */
export const allLifetimes = ["5m", "15m", "1h", "permanent"] as const;

/** Where a rule holds: the default rules, the rules for all repos, or one repo. */
export type RuleScope = "default" | "all" | "repo";

export function ruleScope(r: { repo?: string; source: string }): RuleScope {
  if (r.source === "default" || !r.repo) {
    return "default";
  }
  return r.repo === allRepos ? "all" : "repo";
}

/** The API path of a rule that a user can change: of the repo, or of all repos. */
export function rulePath(repo: string, r: { id: string; repo?: string }): string {
  return r.repo === allRepos
    ? `/api/v1/egress/rules/${r.id}`
    : `/api/v1/repos/${repo}/egress/rules/${r.id}`;
}
