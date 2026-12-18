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
