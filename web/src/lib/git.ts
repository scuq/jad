/** A changed file, as GET /v1/repos/ID/git/status gives it. */
export interface GitFile {
  path: string;
  code: string; // M, A, D, R, U, or ?
  staged?: boolean;
  orig?: string;
}

/** The state of the work tree. */
export interface GitStatus {
  repo: boolean;
  branch?: string;
  files: GitFile[];
}

/** Returns the code of each changed path. */
export function codes(files: GitFile[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of files) {
    out[f.path] = f.code;
  }
  return out;
}

/** Returns each directory that holds a changed file, at any depth. */
export function changedDirs(files: GitFile[]): Set<string> {
  const out = new Set<string>();
  for (const f of files) {
    const parts = f.path.split("/");
    for (let i = 1; i < parts.length; i++) {
      out.add(parts.slice(0, i).join("/"));
    }
  }
  return out;
}

/** Returns the CSS class of a code: new, gone, conflict, or changed. */
export function codeClass(code: string): string {
  switch (code) {
    case "A":
    case "?":
      return "new";
    case "D":
      return "gone";
    case "U":
      return "conflict";
  }
  return "changed";
}
