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
 * Returns the tab label of a session: the name that the user gave it, or the
 * kind and its count among the sessions of that kind, as "Claude 2".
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
  const same = list.filter((x) => x.kind === s.kind).sort((a, b) => a.id - b.id);
  const title = titles[s.kind] ?? s.kind;
  return `${title} ${same.findIndex((x) => x.id === s.id) + 1}`;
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
