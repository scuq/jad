/** A repo with the state of its container, as GET /v1/repos and the topic repos give it. */
export interface Repo {
  id: string;
  name: string;
  path: string;
  state: string;
  container?: string;
  guest: { connected: boolean; version?: string };
  logins?: Record<string, Login>;
  git_mode?: string;
  /** The git mode of the container, if one exists. */
  run_git_mode?: string;
  /** The permission mode of a new chat; empty is auto. */
  chat_mode?: string;
  /** The repo does not get the host skills. */
  no_skills?: boolean;
  /** on or off: the host skills of the container, if one exists. */
  run_skills?: string;
  /** The container runs a jad-guest of an older build: restart it. */
  guest_old?: boolean;
  /** The repo runs on the host, without a container (ADR-014). */
  host?: boolean;
  /** A test container: the ID of its repo (ADR-024). */
  test_of?: string;
  /** The end of a test container. */
  until?: string;
  /** The ports of a test container that its repo reaches besides ssh. */
  test_ports?: number[];
  test_podman?: boolean;
}

/** The lifetimes of a test container. */
export const testLifetimes = ["15m", "1h", "4h", "8h"] as const;

/** Returns the port numbers of a list as "8080, 5432", or null if one is not a port. */
export function parsePorts(text: string): number[] | null {
  const out: number[] = [];
  for (const part of text.split(/[\s,]+/)) {
    if (part === "") {
      continue;
    }
    if (!/^[0-9]{1,5}$/.test(part)) {
      return null;
    }
    const n = Number(part);
    if (n < 1 || n > 65535 || n === 22) {
      return null;
    }
    if (!out.includes(n)) {
      out.push(n);
    }
  }
  return out;
}

/** The git modes, from the least access to the most. */
export const gitModes = [
  { mode: "read-only", text: "The container reads .git and cannot commit." },
  {
    mode: "guarded",
    text: "The container commits, but .git/hooks and .git/config are read-only, so no hook that it writes runs on the host.",
  },
  {
    mode: "read-write",
    text: "The container changes all of .git, also the hooks that git on the host runs.",
  },
] as const;

/** The secret that holds the login of an agent in a repo. */
export interface Login {
  kind: string;
  secret: string;
}

/** The agents that can have a login. */
export const agents = ["claude", "codex"] as const;

/** The login kinds, as GET /v1/login-kinds gives them. */
export type LoginKinds = Record<string, { agent: string; env?: string; file?: string }>;

/** A secret of the store, without its value, as the topic secrets gives it. */
export interface Secret {
  name: string;
  size: number;
  created: string;
  updated: string;
}

/** A grant of a secret to a repo, as the topic secrets.grants/ID gives it. */
export interface Grant {
  id: string;
  repo: string;
  name: string;
  until?: string;
  until_stop?: boolean;
  created: string;
  source: string;
}

/** A secret that a repo asks for, as the topic secrets.requests gives it. */
export interface SecretRequest {
  id: string;
  repo: string;
  name: string;
  known: boolean;
  first: string;
  deadline: string;
  count: number;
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
  /** The /color of a Claude session, as "green"; absent without one. */
  color?: string;
  /** The title of the conversation of a Claude session; absent without one. */
  title?: string;
}

/** The session kinds that the daemon starts. */
export const kinds = ["shell", "claude", "codex"] as const;
export type Kind = (typeof kinds)[number];

/** An egress rule, as the topic egress.rules/ID gives it. */
export interface Rule {
  id: string;
  repo?: string;
  host: string;
  port: number;
  private?: boolean;
  until?: string;
  until_stop?: boolean;
  created: string;
  source: string;
  open?: number;
}

/** A connection that waits for an answer, as the topic egress.requests gives it. */
export interface EgressRequest {
  id: string;
  repo: string;
  host: string;
  port: number;
  first: string;
  deadline: string;
  count: number;
}

/** One connection, as the topic egress.log/ID gives it. */
export interface LogEntry {
  time: string;
  host: string;
  port: number;
  allowed: boolean;
  rule?: string;
  reason?: string;
}

/** The lifetimes of a rule. */
export const lifetimes = ["5m", "15m", "1h", "stop", "permanent"] as const;

/** A host folder that a repo container sees at /folders/NAME. */
export interface FolderGrant {
  id: string;
  repo: string;
  path: string;
  name: string;
  write?: boolean;
  /** The directory of the registered repo that the grant shows, if any. */
  shared?: string;
  until?: string;
  until_stop?: boolean;
  created: string;
}
