/** The kinds of file that the explorer shows with their own icon and tone. */
export type FileKind = "code" | "data" | "doc" | "image" | "config" | "script" | "plain";

const byExt: Record<string, FileKind> = {};
for (const e of "go rs ts tsx js jsx mjs cjs svelte vue py rb java kt c h cc cpp hpp cs swift php lua zig sql css scss html".split(
  " ",
)) {
  byExt[e] = "code";
}
for (const e of "json jsonc yaml yml xml csv".split(" ")) {
  byExt[e] = "data";
}
for (const e of "md markdown txt rst adoc".split(" ")) {
  byExt[e] = "doc";
}
for (const e of "png jpg jpeg gif webp svg ico bmp avif".split(" ")) {
  byExt[e] = "image";
}
for (const e of "toml ini cfg conf lock env mod sum".split(" ")) {
  byExt[e] = "config";
}
for (const e of "sh bash zsh fish ps1 bat".split(" ")) {
  byExt[e] = "script";
}
const byName: Record<string, FileKind> = {
  Makefile: "script",
  Dockerfile: "config",
  Containerfile: "config",
  ".gitignore": "config",
  ".editorconfig": "config",
  LICENSE: "doc",
};

/** Returns the kind of a file from its name. */
export function fileKind(name: string): FileKind {
  const known = byName[name];
  if (known) {
    return known;
  }
  const dot = name.lastIndexOf(".");
  return dot > 0 ? (byExt[name.slice(dot + 1).toLowerCase()] ?? "plain") : "plain";
}
