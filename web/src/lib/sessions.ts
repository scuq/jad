import type { SessionInfo } from "./types";

const titles: Record<string, string> = {
  claude: "Claude",
  chat: "Claude chat",
  codex: "Codex",
  shell: "Shell",
  "login-claude": "Claude login",
  "login-codex": "Codex login",
};

/**
 * Returns the tab label of a session: the name that the user gave it, the
 * title of the Claude conversation, or the kind and its count among the
 * sessions of that kind, as "Claude 2".
 */
export function sessionLabel(
  list: SessionInfo[],
  s: SessionInfo,
  names: Record<string, string>,
  repo: string,
): string {
  const given = names[`${repo}/${s.id}`]?.trim();
  if (given) {
    return given;
  }
  const title = s.title?.trim();
  if (title) {
    return title;
  }
  const same = list.filter((x) => x.kind === s.kind).sort((a, b) => a.id - b.id);
  const kind = titles[s.kind] ?? s.kind;
  return `${kind} ${same.findIndex((x) => x.id === s.id) + 1}`;
}

/** Returns the session kind that a + menu entry starts: claude starts a chat
 * when the user chose the chat (ADR-010). */
export function sessionKind(k: string, claudeChat: boolean): string {
  return k === "claude" && claudeChat ? "chat" : k;
}

/** Reads the session names that the page stored. Only string values stay. */
export function parseNames(text: string | null): Record<string, string> {
  try {
    const v: unknown = JSON.parse(text ?? "{}");
    if (!v || typeof v !== "object") {
      return {};
    }
    return Object.fromEntries(
      Object.entries(v as Record<string, unknown>).filter(
        (e): e is [string, string] => typeof e[1] === "string" && e[1].length <= 64,
      ),
    );
  } catch {
    return {};
  }
}

/** The colors of /color in Claude Code, toned for the Noir theme. */
const colors: Record<string, string> = {
  red: "#e5484d",
  orange: "#f08c3a",
  yellow: "#e8c547",
  green: "#46b97a",
  cyan: "#3fb8c9",
  blue: "#4e8ff0",
  purple: "#9b6ef0",
  pink: "#e86fb0",
};

/** Returns the CSS color of a session color name, or null for none or an unknown one. */
export function sessionColor(name: string | undefined): string | null {
  return (name && Object.hasOwn(colors, name) && colors[name]) || null;
}

/** What a chat session reports to its tab: only states that the stream of Claude shows. */
export interface ChatActivity {
  /** A turn runs. */
  busy: boolean;
  /** A permission request or a question waits for the user. */
  waiting: boolean;
  /** Claude started and waits for a message. */
  ready: boolean;
  /** The exit code once the process ended, else null. */
  exited: number | null;
  /** The number of items of the chat, to see new output. */
  count: number;
  /** False while the daemon replays its buffer: new items then are not new output. */
  settled: boolean;
}

/** The state that the indicator of a session tab shows. */
export type TabState = "failed" | "ended" | "offline" | "waiting" | "working" | "ready" | "running";

/**
 * Returns the state of a session tab from the session list of the daemon,
 * the guest connection, and for a chat what the chat stream reports. A
 * terminal session has no activity state: it is only running.
 */
export function tabState(s: SessionInfo, connected: boolean, chat?: ChatActivity): TabState {
  if (!s.running) {
    return s.exit_code !== 0 ? "failed" : "ended";
  }
  if (!connected) {
    return "offline";
  }
  if (chat?.exited != null) {
    return chat.exited !== 0 ? "failed" : "ended";
  }
  if (chat?.waiting) {
    return "waiting";
  }
  if (chat?.busy) {
    return "working";
  }
  return chat?.ready ? "ready" : "running";
}

/** Reports whether Claude Code is active in the session: a chat works or
 * waits for an answer, or a Claude terminal UI runs. The terminal UI reports
 * no activity, so a running one counts as active. */
export function claudeActive(s: SessionInfo, state: TabState): boolean {
  if (s.kind === "chat") {
    return state === "working" || state === "waiting";
  }
  return s.kind === "claude" && state === "running";
}

/** The text of a tab state, for the tooltip and screen readers. */
export const tabStateText: Record<TabState, string> = {
  failed: "failed",
  ended: "ended",
  offline: "disconnected",
  waiting: "waits for you",
  working: "working",
  ready: "ready",
  running: "running",
};
