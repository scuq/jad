/** Returns the ticket of an `jad open` link, or null. */
export function ticketFromHash(hash: string): string | null {
  const m = /^#ticket=([0-9a-f]{64})$/.exec(hash);
  return m?.[1] ?? null;
}

/** Returns the error text of a failed API response. */
export async function errorText(r: Response): Promise<string> {
  try {
    const body = (await r.json()) as { error?: string };
    return body.error ?? `${r.status} ${r.statusText}`;
  } catch {
    return `${r.status} ${r.statusText}`;
  }
}

/** Sends JSON to the API. */
export function send(path: string, method: string, body?: unknown): Promise<Response> {
  return fetch(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

/** The bridge of the desktop app (desktop/preload.js). */
export interface DesktopBridge {
  /** Returns a new one-time login ticket from `jad open --json`. */
  ticket(): Promise<string>;
  /** Calls fn when `jad open` runs again while the app is open. */
  onLogin(fn: () => void): void;
}

/** Returns the bridge of the desktop app, or undefined in a browser. */
export function desktopBridge(): DesktopBridge | undefined {
  return (window as { jadDesktop?: DesktopBridge }).jadDesktop;
}
