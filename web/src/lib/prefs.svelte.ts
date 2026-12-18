// The view preferences that all open chats share, kept in localStorage.
import type { UsageShow } from "./chat";

const KEY = "aditor.chatUsage";

export const prefs = $state<{ usage: UsageShow }>({
  usage: localStorage.getItem(KEY) === "cost" ? "cost" : "tokens",
});

/** Switches the line under a turn between tokens and cost. */
export function toggleUsage(): void {
  prefs.usage = prefs.usage === "tokens" ? "cost" : "tokens";
  localStorage.setItem(KEY, prefs.usage);
}
