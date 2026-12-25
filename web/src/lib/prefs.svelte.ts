// The view preferences of this browser, kept in localStorage.
import type { UsageShow } from "./chat";
import { type FileSort, fileSorts } from "./editor";

const KEY = "jad.chatUsage";
const LABELS = "jad.tabLabels";
const SORT = "jad.fileSort";
const savedSort = localStorage.getItem(SORT) as FileSort | null;

export const prefs = $state<{ usage: UsageShow; tabLabels: boolean; fileSort: FileSort }>({
  usage: localStorage.getItem(KEY) === "cost" ? "cost" : "tokens",
  tabLabels: localStorage.getItem(LABELS) === "on",
  fileSort: savedSort !== null && fileSorts.includes(savedSort) ? savedSort : "oldest",
});

/** Switches the line under a turn between tokens and cost. */
export function toggleUsage(): void {
  prefs.usage = prefs.usage === "tokens" ? "cost" : "tokens";
  localStorage.setItem(KEY, prefs.usage);
}

/** Shows or hides the names next to the icons of the view tabs. */
export function setTabLabels(on: boolean): void {
  prefs.tabLabels = on;
  localStorage.setItem(LABELS, on ? "on" : "off");
}

/** Switches the explorer to the next sort order: oldest, newest, name. */
export function nextFileSort(): void {
  prefs.fileSort =
    fileSorts[(fileSorts.indexOf(prefs.fileSort) + 1) % fileSorts.length] ?? "oldest";
  localStorage.setItem(SORT, prefs.fileSort);
}
