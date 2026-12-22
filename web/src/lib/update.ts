// A window that stays open across an upgrade of jad keeps the client of the
// old build. These functions find that out, so the workbench can offer a
// reload. It does not reload by itself: an editor can hold unsaved text.

/** Returns the path of the entry script of a page of the daemon, or null. */
export function entryScript(html: string): string | null {
  const m = /<script\b[^>]*\btype="module"[^>]*\bsrc="([^"]+)"/.exec(html);
  return m?.[1] ?? null;
}

/** Returns the path of the entry script that this page runs, or null. */
export function currentEntry(): string | null {
  const s = document.querySelector<HTMLScriptElement>('script[type="module"][src]');
  return s ? new URL(s.src, location.href).pathname : null;
}

/**
 * Reports whether the daemon serves another build than current. It asks for
 * /index.html, which the service worker does not answer from its cache. A
 * failed request reports false: the daemon is down, and the page says so.
 */
export async function newBuild(current: string | null): Promise<boolean> {
  if (!current) {
    return false;
  }
  try {
    const r = await fetch("/index.html", { cache: "no-store" });
    if (!r.ok) {
      return false;
    }
    const entry = entryScript(await r.text());
    return entry !== null && entry !== current;
  } catch {
    return false;
  }
}

/**
 * Returns the version of the daemon for the status bar, as v0.3.4. A build
 * between two tags keeps the suffix of git describe, as v0.3.4-2-gabc123.
 */
export function versionLabel(v: string): string {
  if (v === "") {
    return "";
  }
  return /^[0-9]/.test(v) ? `v${v}` : v;
}

/** Returns the version of the daemon, or "" if the status fails. */
export async function daemonVersion(): Promise<string> {
  try {
    const r = await fetch("/api/v1/status");
    if (!r.ok) {
      return "";
    }
    return ((await r.json()) as { version?: string }).version ?? "";
  } catch {
    return "";
  }
}
