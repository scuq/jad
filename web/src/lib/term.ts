/**
 * The terminal socket /ws/term. One socket carries all terminals of a tab;
 * each terminal is a channel. Binary frames are a 4-byte big-endian
 * channel number and then the bytes. Text frames are JSON control messages.
 */

/** A control message of the terminal socket. */
export interface TermMsg {
  op: string;
  ch: number;
  repo?: string;
  session?: number;
  cols?: number;
  rows?: number;
  code?: number;
  error?: string;
}

/** What a terminal gets from its channel. */
export interface TermHandlers {
  /** Output bytes. */
  data(bytes: Uint8Array): void;
  /** Clear the screen: the whole buffer of the daemon follows. */
  reset(): void;
  /** The process ended. */
  exit(code: number): void;
  /** The daemon refused a request of this channel. */
  error(text: string): void;
}

/** Returns a binary frame for channel ch. */
export function frame(ch: number, data: Uint8Array): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(4 + data.length);
  new DataView(out.buffer).setUint32(0, ch);
  out.set(data, 4);
  return out;
}

/** Splits a binary frame into its channel and its bytes, or returns null. */
export function parseFrame(buf: ArrayBuffer): { ch: number; data: Uint8Array } | null {
  if (buf.byteLength < 4) {
    return null;
  }
  return {
    ch: new DataView(buf).getUint32(0),
    data: new Uint8Array(buf, 4),
  };
}

/** Converts the string of xterm.js onBinary, one byte for each character. */
export function binaryString(s: string): Uint8Array {
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) {
    out[i] = s.charCodeAt(i) & 0xff;
  }
  return out;
}

/** Calls the handler that a control message names. */
export function dispatch(m: TermMsg, h: TermHandlers): void {
  switch (m.op) {
    case "attached":
    case "reset":
      h.reset();
      break;
    case "exit":
      h.exit(m.code ?? -1);
      break;
    case "error":
      h.error(m.error ?? "error");
      break;
  }
}

const encoder = new TextEncoder();

/** One terminal on the socket. */
export class Channel {
  cols = 0;
  rows = 0;

  constructor(
    private sock: TermSocket,
    readonly ch: number,
    readonly repo: string,
    readonly session: number,
    readonly h: TermHandlers,
  ) {}

  /** Sends keyboard input. */
  input(data: string | Uint8Array): void {
    this.sock.sendBinary(frame(this.ch, typeof data === "string" ? encoder.encode(data) : data));
  }

  /** Sends the terminal size. */
  resize(cols: number, rows: number): void {
    this.cols = cols;
    this.rows = rows;
    this.sock.sendText({ op: "resize", ch: this.ch, cols, rows });
  }

  /** Detaches. The session keeps running in the container. */
  close(): void {
    this.sock.detach(this);
  }

  attachMsg(): TermMsg {
    const m: TermMsg = {
      op: "attach",
      ch: this.ch,
      repo: this.repo,
      session: this.session,
    };
    if (this.cols > 0 && this.rows > 0) {
      m.cols = this.cols;
      m.rows = this.rows;
    }
    return m;
  }
}

/**
 * The terminal socket. After a reconnect it attaches each channel again,
 * and each terminal gets the whole buffer again.
 */
export class TermSocket {
  private ws: WebSocket | null = null;
  private chans = new Map<number, Channel>();
  private next = 1;
  private delay = 500;
  private closed = false;

  constructor(
    private url: string,
    private onState: (up: boolean) => void,
  ) {}

  connect(): void {
    this.closed = false;
    const ws = new WebSocket(this.url);
    ws.binaryType = "arraybuffer";
    this.ws = ws;
    ws.onopen = () => {
      this.delay = 500;
      this.onState(true);
      for (const c of this.chans.values()) {
        this.sendText(c.attachMsg());
      }
    };
    ws.onmessage = (ev) => {
      if (ev.data instanceof ArrayBuffer) {
        const f = parseFrame(ev.data);
        if (f) {
          this.chans.get(f.ch)?.h.data(f.data);
        }
        return;
      }
      const m = JSON.parse(String(ev.data)) as TermMsg;
      const c = this.chans.get(m.ch);
      if (c) {
        dispatch(m, c.h);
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

  /** Opens a channel to a session. */
  open(repo: string, session: number, h: TermHandlers, cols = 0, rows = 0): Channel {
    const c = new Channel(this, this.next++, repo, session, h);
    c.cols = cols;
    c.rows = rows;
    this.chans.set(c.ch, c);
    this.sendText(c.attachMsg());
    return c;
  }

  detach(c: Channel): void {
    if (this.chans.delete(c.ch)) {
      this.sendText({ op: "detach", ch: c.ch });
    }
  }

  close(): void {
    this.closed = true;
    this.ws?.close();
  }

  sendText(m: TermMsg): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(m));
    }
  }

  sendBinary(b: Uint8Array<ArrayBuffer>): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(b);
    }
  }
}

/** The largest text that a program in the terminal can copy (OSC 52). */
export const maxCopy = 1 << 20;

/** The time after a key press in which a copy of a program counts. */
export const copyWindow = 2000;

/**
 * Returns the text of an OSC 52 sequence ("c;BASE64"), or null for a read
 * ("?"), bad base64, or a text above maxCopy. The page never answers a
 * read: a program in the container must not see the clipboard.
 */
export function osc52Text(data: string): string | null {
  const semi = data.indexOf(";");
  if (semi < 0) {
    return null;
  }
  const b64 = data.slice(semi + 1);
  if (b64 === "?" || b64 === "" || b64.length > (maxCopy * 4) / 3 + 4) {
    return null;
  }
  try {
    const bin = atob(b64);
    const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

/** Returns uri if a click on a terminal link may open it: http and https only. */
export function linkTarget(uri: string): string | null {
  try {
    const u = new URL(uri);
    return u.protocol === "http:" || u.protocol === "https:" ? u.href : null;
  } catch {
    return null;
  }
}

/** Reports whether a key event is the copy key of a terminal: Ctrl+Shift+C, or Cmd+C on macOS. */
export function isCopyKey(
  e: Pick<KeyboardEvent, "key" | "ctrlKey" | "shiftKey" | "metaKey" | "altKey">,
  mac: boolean,
): boolean {
  if (e.key.toLowerCase() !== "c" || e.altKey) {
    return false;
  }
  return mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && e.shiftKey && !e.metaKey;
}
