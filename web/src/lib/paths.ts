/** One part of the path line of the folder dialog. */
export interface Crumb {
  label: string;
  path: string;
}

/**
 * Returns the parts of path from the home directory down, with "~" for the
 * home directory. A path outside home gives only the home part.
 */
export function crumbs(home: string, path: string): Crumb[] {
  const out: Crumb[] = [{ label: "~", path: home }];
  if (path === home || !path.startsWith(`${home}/`)) {
    return out;
  }
  let cur = home;
  for (const part of path.slice(home.length + 1).split("/")) {
    if (part === "") {
      continue;
    }
    cur = `${cur}/${part}`;
    out.push({ label: part, path: cur });
  }
  return out;
}

/** Returns path with "~" in place of the home directory. */
export function short(home: string, path: string): string {
  if (path === home) {
    return "~";
  }
  return path.startsWith(`${home}/`) ? `~${path.slice(home.length)}` : path;
}
