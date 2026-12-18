import type { Grant, LoginKinds, Repo } from "./types";

/**
 * Returns what uses the secret name: each repo with a grant for it, and each
 * repo whose agent login names it. The remove dialog lists them.
 */
export function holders(name: string, grants: Grant[], repos: Repo[]): string[] {
  const repoName = (id: string) => repos.find((r) => r.id === id)?.name ?? id;
  const out = new Set<string>();
  for (const g of grants) {
    if (g.name === name) {
      out.add(`${repoName(g.repo)} (grant)`);
    }
  }
  for (const r of repos) {
    for (const [agent, l] of Object.entries(r.logins ?? {})) {
      if (l.secret === name) {
        out.add(`${r.name} (${agent} login)`);
      }
    }
  }
  return [...out].sort();
}

/**
 * Returns the login kinds of an agent: a token kind first, because a login
 * token is the usual case, then by name.
 */
export function kindsFor(agent: string, kinds: LoginKinds): string[] {
  const token = (n: string) => (n.endsWith("-token") ? 0 : 1);
  return Object.entries(kinds)
    .filter(([, k]) => k.agent === agent)
    .map(([name]) => name)
    .sort((a, b) => token(a) - token(b) || a.localeCompare(b));
}

/** Writes a size in bytes for people. */
export function sizeText(n: number): string {
  if (n < 1024) {
    return `${n} bytes`;
  }
  return `${(n / 1024).toFixed(1)} KiB`;
}
