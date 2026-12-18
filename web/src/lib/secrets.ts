import type { Grant, Login, LoginKinds, Repo } from "./types";

/**
 * Returns what uses the secret name: each repo with a grant for it, each
 * repo whose agent login names it, and each login for all repos that names
 * it. The remove dialog lists them.
 */
export function holders(
  name: string,
  grants: Grant[],
  repos: Repo[],
  defaults: Record<string, Login> = {},
): string[] {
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
  for (const [agent, l] of Object.entries(defaults)) {
    if (l.secret === name) {
      out.add(`all repos (${agent} login)`);
    }
  }
  return [...out].sort();
}

/** Names the variable or the file that gives a login of kind to a session. */
export function givenAs(kind: string, kinds: LoginKinds): string {
  const k = kinds[kind];
  if (k?.file) {
    return `~/${k.file}`;
  }
  return k?.env ?? kind;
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
