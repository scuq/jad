/** A repo with the state of its container, as GET /v1/repos and the topic repos give it. */
export interface Repo {
  id: string;
  name: string;
  path: string;
  state: string;
  container?: string;
  guest: { connected: boolean; version?: string };
}

/** A session in a container, as the topic sessions/ID gives it. */
export interface SessionInfo {
  id: number;
  name: string;
  kind: string;
  argv: string[];
  running: boolean;
  exit_code: number;
  started: number;
}

/** The session kinds that the daemon starts. */
export const kinds = ["shell", "claude", "codex"] as const;
export type Kind = (typeof kinds)[number];
