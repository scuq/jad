import { send } from "./auth";

const images = new Set([".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".ico", ".svg"]);
const markdown = new Set([".md", ".markdown"]);

/** Returns the kind of preview of a file, or null if it has none. */
export function previewKind(path: string): "markdown" | "image" | null {
  const dot = path.lastIndexOf(".");
  const ext = dot > path.lastIndexOf("/") ? path.slice(dot).toLowerCase() : "";
  if (markdown.has(ext)) {
    return "markdown";
  }
  return images.has(ext) ? "image" : null;
}

/** Encodes each part of a path for a URL, and keeps the slashes. */
export function encodePath(path: string): string {
  return path.split("/").map(encodeURIComponent).join("/");
}

let base: string | null = null;
const tokens = new Map<string, { token: string; until: number }>();

/**
 * Returns the start of each preview URL: the preview origin, and on the
 * gateway the path of the daemon of the user.
 */
export function previewBase(hostname: string, port: number, prefix = ""): string {
  const host = hostname.includes(":") && !hostname.startsWith("[") ? `[${hostname}]` : hostname;
  return `https://${host}:${port}${prefix}`;
}

async function previewOrigin(): Promise<string> {
  if (base === null) {
    const r = await fetch("/api/me");
    const me = (await r.json()) as { preview_port: number; preview_prefix?: string };
    base = previewBase(location.hostname, me.preview_port, me.preview_prefix ?? "");
  }
  return base;
}

/**
 * Returns the URL of a preview of a Markdown text that is no file, as the
 * plan of a chat. The daemon keeps the text for an hour.
 */
export async function docPreviewURL(repo: string, name: string, markdown: string): Promise<string> {
  const p = await previewOrigin();
  const r = await send(`/api/v1/repos/${repo}/preview/doc`, "POST", { name, markdown });
  if (!r.ok) {
    throw new Error(((await r.json()) as { error: string }).error);
  }
  const j = (await r.json()) as { token: string };
  return `${p}/${j.token}/preview.md`;
}

/**
 * Returns the URL of the preview of a file. The preview origin is a port of
 * its own; a token names the repo and ends after an hour.
 */
export async function previewURL(repo: string, path: string, version: number): Promise<string> {
  const p = await previewOrigin();
  let t = tokens.get(repo);
  // A minute of margin: a page that loads late must not get a 404.
  if (!t || t.until - Date.now() < 60_000) {
    const r = await send(`/api/v1/repos/${repo}/preview`, "POST");
    if (!r.ok) {
      throw new Error(((await r.json()) as { error: string }).error);
    }
    const j = (await r.json()) as { token: string; until: string };
    t = { token: j.token, until: Date.parse(j.until) };
    tokens.set(repo, t);
  }
  return `${p}/${t.token}/${encodePath(path)}?v=${version}`;
}
