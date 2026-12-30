// The view preferences of this browser, kept in localStorage.
import type { UsageShow } from "./chat";
import { type FileSort, fileSorts, reverseSort } from "./editor";

const KEY = "jad.chatUsage";
const LABELS = "jad.tabLabels";
const SORT = "jad.fileSort";
const savedSort = localStorage.getItem(SORT) as FileSort | null;

export const prefs = $state<{ usage: UsageShow; tabLabels: boolean; fileSort: FileSort }>({
  usage: localStorage.getItem(KEY) === "cost" ? "cost" : "tokens",
  tabLabels: localStorage.getItem(LABELS) === "on",
  fileSort: savedSort !== null && fileSorts.includes(savedSort) ? savedSort : "name",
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

/** Sets the sort order of the explorer. */
export function setFileSort(sort: FileSort): void {
  prefs.fileSort = sort;
  localStorage.setItem(SORT, sort);
}

/** Sorts the explorer in the other direction: Z to A, or newest first. */
export function reverseFileSort(): void {
  setFileSort(reverseSort(prefs.fileSort));
}
