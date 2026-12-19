// The report of the janitor (ADR-017), from GET /api/v1/janitor.

export interface JanitorItem {
  id: string;
  kind: string;
  repo?: string;
  repo_name?: string;
  label: string;
  target: string;
  bytes: number;
  partial?: boolean;
  modified?: string;
  safe: boolean;
  skip?: string;
  note?: string;
}

export interface JanitorContainer {
  name: string;
  state: string;
  image?: string;
  repo?: string;
  repo_name?: string;
  known: boolean;
  legacy: boolean;
  guest_old?: boolean;
}

export interface JanitorProcess {
  pid: number;
  exe: string;
  args: string;
  role: "daemon" | "guest" | "part" | "client" | "unknown";
  repo?: string;
}

export interface JanitorReport {
  scanned: string;
  days: number;
  daemon: { pid: number; version: string; guest: string; started: string; socket: string };
  proxy: { repos: number; rules: number; requests: number };
  containers: JanitorContainer[];
  processes: JanitorProcess[];
  items: JanitorItem[];
  reclaim: number;
}

export interface JanitorResult {
  id: string;
  kind: string;
  label: string;
  bytes: number;
  error?: string;
}

// The heading of each kind, in the order of the view.
export const kindTitles: Record<string, string> = {
  cache: "Tool caches in home volumes",
  claude: "Old Claude data",
  "image.dangling": "Images without a name",
  "image.legacy": "Images of aditor",
  "container.orphan": "Stopped containers of removed repos",
  "guest.old": "Guest binaries of older builds",
  "state.orphan": "State of removed repos",
  "volume.orphan": "Home volumes of removed repos",
  "volume.legacy": "Home volumes of aditor",
  "build.output": "Build outputs in repos",
};

export interface Group {
  kind: string;
  title: string;
  items: JanitorItem[];
  bytes: number;
}

// groups returns the items by kind, in the order of kindTitles, with an
// unknown kind at the end.
export function groups(items: JanitorItem[]): Group[] {
  const order = Object.keys(kindTitles);
  const by = new Map<string, Group>();
  for (const it of items) {
    let g = by.get(it.kind);
    if (!g) {
      g = { kind: it.kind, title: kindTitles[it.kind] ?? it.kind, items: [], bytes: 0 };
      by.set(it.kind, g);
    }
    g.items.push(it);
    g.bytes += it.bytes;
  }
  const rank = (k: string): number => {
    const i = order.indexOf(k);
    return i < 0 ? order.length : i;
  };
  return [...by.values()].sort((a, b) => rank(a.kind) - rank(b.kind));
}

// removable reports that a clean can remove the item now.
export function removable(it: JanitorItem): boolean {
  return !it.skip;
}

// defaultPick returns the IDs that the view selects first: the safe items
// that can go now.
export function defaultPick(items: JanitorItem[]): Set<string> {
  return new Set(items.filter((it) => it.safe && removable(it)).map((it) => it.id));
}

// picked returns the selected items that can go, and their bytes. An ID
// of an item that is gone or that stays is not in it.
export function picked(
  items: JanitorItem[],
  sel: Set<string>,
): { items: JanitorItem[]; bytes: number; unsafe: number } {
  const list = items.filter((it) => sel.has(it.id) && removable(it));
  return {
    items: list,
    bytes: list.reduce((n, it) => n + it.bytes, 0),
    unsafe: list.filter((it) => !it.safe).length,
  };
}

// bytesText formats a size in powers of 1024, with the unit.
export function bytesText(n: number): string {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return i === 0 ? `${n} B` : `${v.toFixed(1)} ${units[i]}`;
}

// ageText tells how long ago a time was, for the data age of the report.
export function ageText(iso: string, now: number): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (s < 60) return `${s} s ago`;
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  return `${Math.floor(s / 3600)} h ago`;
}
