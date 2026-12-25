/** The state of the topic files/ID: the generation of each changed path. */
export interface FileChanges {
  gen: number;
  reset: number;
  paths: Record<string, number>;
}

/** Returns the path of name in dir, with "." as the top directory. */
export function join(dir: string, name: string): string {
  return dir === "." ? name : `${dir}/${name}`;
}

/** Returns the directory of a path, "." for a file at the top. */
export function parentDir(path: string): string {
  const i = path.lastIndexOf("/");
  return i < 0 ? "." : path.slice(0, i);
}

/** Reports whether path changed after the generation since. */
export function changedSince(path: string, since: number, fc: FileChanges): boolean {
  return fc.reset > since || (fc.paths[path] ?? 0) > since;
}

/** Returns the loaded directories whose entries can have changed after since. */
export function dirsToRefresh(loaded: string[], since: number, fc: FileChanges): string[] {
  if (fc.reset > since) {
    return loaded;
  }
  const want = new Set<string>();
  for (const [p, gen] of Object.entries(fc.paths)) {
    if (gen > since) {
      want.add(parentDir(p));
    }
  }
  return loaded.filter((d) => want.has(d));
}

/** The order of the entries of a directory in the explorer. */
export type FileSort = "oldest" | "newest" | "name";

/** The sort orders in the sequence of the sort button. */
export const fileSorts: FileSort[] = ["oldest", "newest", "name"];

const byName = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

/**
 * Sorts the entries of a directory: directories first, then by the
 * modification time or by the name. Names compare numbers as numbers, so
 * PHASE-30 comes before PHASE-128. Equal times compare by the name. An entry
 * without mtime, from an older guest, has the time 0.
 */
export function sortEntries<T extends { name: string; dir?: boolean; mtime?: number }>(
  list: T[],
  sort: FileSort,
): T[] {
  return [...list].sort((a, b) => {
    if (!!a.dir !== !!b.dir) {
      return a.dir ? -1 : 1;
    }
    const t = (a.mtime ?? 0) - (b.mtime ?? 0);
    if (sort === "oldest" && t !== 0) return t;
    if (sort === "newest" && t !== 0) return -t;
    return byName.compare(a.name, b.name);
  });
}
