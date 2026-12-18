/** One message of the event socket /ws. */
export interface Envelope {
  v: number;
  type: "snapshot" | "error";
  topic?: string;
  seq: number;
  data?: unknown;
}

/**
 * Reports whether env is newer than the last snapshot of its topic, and
 * records it. The server can finish an older snapshot after a newer one.
 */
export function isNewer(last: Map<string, number>, env: Envelope): boolean {
  if (!env.topic) {
    return true;
  }
  const prev = last.get(env.topic);
  if (prev !== undefined && env.seq <= prev) {
    return false;
  }
  last.set(env.topic, env.seq);
  return true;
}

type Handler = (data: unknown, error?: string) => void;

/**
 * The event socket. It subscribes again to each topic after a reconnect,
 * and waits 0.5 s to 10 s between tries.
 */
export class Realtime {
  private ws: WebSocket | null = null;
  // Each topic has a set of handlers and the last data, so a second
  // subscriber of a topic gets the state at once.
  private handlers = new Map<string, Set<Handler>>();
  private data = new Map<string, unknown>();
  private last = new Map<string, number>();
  private delay = 500;
  private closed = false;

  constructor(
    private url: string,
    private onState: (up: boolean) => void,
  ) {}

  connect(): void {
    this.closed = false;
    const ws = new WebSocket(this.url);
    this.ws = ws;
    ws.onopen = () => {
      this.delay = 500;
      this.last.clear();
      this.data.clear();
      this.onState(true);
      for (const topic of this.handlers.keys()) {
        this.sendSub(topic);
      }
    };
    ws.onmessage = (ev) => {
      const env = JSON.parse(String(ev.data)) as Envelope;
      if (!env.topic || !isNewer(this.last, env)) {
        return;
      }
      const hs = this.handlers.get(env.topic) ?? new Set<Handler>();
      if (env.type === "error") {
        for (const h of hs) {
          h(undefined, (env.data as { error?: string })?.error ?? "error");
        }
      } else {
        this.data.set(env.topic, env.data);
        for (const h of hs) {
          h(env.data);
        }
      }
    };
    ws.onclose = () => {
      this.ws = null;
      this.onState(false);
      if (!this.closed) {
        setTimeout(() => this.connect(), this.delay);
        this.delay = Math.min(this.delay * 2, 10_000);
      }
    };
  }

  subscribe(topic: string, h: Handler): () => void {
    let hs = this.handlers.get(topic);
    if (!hs) {
      hs = new Set();
      this.handlers.set(topic, hs);
      this.sendSub(topic);
    } else if (this.data.has(topic)) {
      h(this.data.get(topic));
    }
    hs.add(h);
    return () => {
      const set = this.handlers.get(topic);
      if (!set?.delete(h) || set.size > 0) {
        return;
      }
      this.handlers.delete(topic);
      this.data.delete(topic);
      this.last.delete(topic);
      if (this.ws?.readyState === WebSocket.OPEN) {
        this.ws.send(JSON.stringify({ type: "unsub", topic }));
      }
    };
  }

  close(): void {
    this.closed = true;
    this.ws?.close();
  }

  private sendSub(topic: string): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ type: "sub", topic }));
    }
  }
}
