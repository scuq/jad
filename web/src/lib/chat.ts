/**
 * The chat of a Claude session of kind chat (ADR-010). The guest relays the
 * stream-json output of claude -p as the bytes of the session; this module
 * turns the lines into the items that the chat view shows. All text in the
 * items is shown as text, never as HTML: the output is untrusted.
 */

/** One permission request of Claude, as the guest relays it. */
export interface PermItem {
  kind: "perm";
  request: string;
  tool: string;
  description: string;
  input: unknown;
  toolUse: string;
  /** Set when answered here, or when the tool result shows the request is done. */
  answer: "" | "allow" | "deny" | "gone";
}

export interface ToolItem {
  kind: "tool";
  id: string;
  name: string;
  input: unknown;
  result: string | null;
  error: boolean;
}

/** An item of the chat, in the order of the output. */
export type ChatItem =
  | { kind: "user"; text: string }
  | { kind: "text"; text: string; live?: boolean }
  | { kind: "note"; text: string; error?: boolean }
  | ToolItem
  | PermItem;

/** What the chat view shows. */
export interface ChatState {
  items: ChatItem[];
  /** A turn runs: Claude works on a message. */
  busy: boolean;
  mode: string;
  model: string;
  /** The message that streams now, and the index of its text item. An index,
   * not the item: the view keeps the state in a proxy. */
  live: { msg: string; at: number } | null;
}

export function newChat(): ChatState {
  return { items: [], busy: false, mode: "default", model: "", live: null };
}

/** The longest tool result that the view keeps; the rest is cut. */
export const resultMax = 8000;

type Obj = Record<string, unknown>;

function obj(v: unknown): Obj | null {
  return v !== null && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : null;
}

function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

/** Returns the text of a tool result content: a string or text blocks. */
function contentText(c: unknown): string {
  if (typeof c === "string") {
    return c;
  }
  if (Array.isArray(c)) {
    return c
      .map((b) => {
        const o = obj(b);
        return o?.type === "text" ? str(o.text) : o?.type === "image" ? "[image]" : "";
      })
      .filter((t) => t !== "")
      .join("\n");
  }
  return "";
}

function cut(s: string): string {
  return s.length > resultMax
    ? `${s.slice(0, resultMax)}\n… (${s.length - resultMax} more characters)`
    : s;
}

function liveItem(st: ChatState): { kind: "text"; text: string; live?: boolean } | null {
  const it = st.live ? st.items[st.live.at] : undefined;
  return it?.kind === "text" ? it : null;
}

function endLive(st: ChatState): void {
  const it = liveItem(st);
  if (it) {
    it.live = false;
  }
  st.live = null;
}

/** Applies one output line to the state. A line that is not JSON is skipped. */
export function applyLine(st: ChatState, line: string): void {
  let v: unknown;
  try {
    v = JSON.parse(line);
  } catch {
    return; // the cut start of a replay, or text on stderr
  }
  const m = obj(v);
  if (!m) {
    return;
  }
  switch (m.type) {
    case "system": {
      if (m.subtype === "init") {
        st.model = str(m.model) || st.model;
        st.mode = str(m.permissionMode) || st.mode;
      } else if (m.subtype === "permission_denied") {
        st.items.push({ kind: "note", text: str(m.message) || "Permission denied.", error: true });
      }
      return;
    }
    case "stream_event": {
      const ev = obj(m.event);
      if (ev?.type === "message_start") {
        st.busy = true;
        return;
      }
      const d = obj(ev?.delta);
      if (ev?.type !== "content_block_delta" || d?.type !== "text_delta") {
        return;
      }
      const msg = str(m.api_message_id) || str(obj(ev.message)?.id);
      if (!st.live || st.live.msg !== msg) {
        endLive(st);
        st.items.push({ kind: "text", text: "", live: true });
        st.live = { msg, at: st.items.length - 1 };
      }
      const it = liveItem(st);
      if (it) {
        it.text += str(d.text);
      }
      return;
    }
    case "assistant": {
      const msg = obj(m.message);
      const id = str(msg?.id);
      const blocks = Array.isArray(msg?.content) ? msg.content : [];
      for (const b of blocks) {
        const o = obj(b);
        if (o?.type === "text") {
          const it = st.live?.msg === id ? liveItem(st) : null;
          if (it) {
            // The full block replaces the text that streamed.
            it.text = str(o.text);
            endLive(st);
          } else {
            st.items.push({ kind: "text", text: str(o.text) });
          }
        } else if (o?.type === "tool_use") {
          endLive(st);
          st.items.push({
            kind: "tool",
            id: str(o.id),
            name: str(o.name),
            input: o.input,
            result: null,
            error: false,
          });
        }
      }
      return;
    }
    case "user": {
      const msg = obj(m.message);
      const c = msg?.content;
      if (typeof c === "string") {
        st.items.push({ kind: "user", text: c });
        st.busy = true;
        return;
      }
      for (const b of Array.isArray(c) ? c : []) {
        const o = obj(b);
        if (o?.type === "tool_result") {
          const id = str(o.tool_use_id);
          const tool = st.items.find((i): i is ToolItem => i.kind === "tool" && i.id === id);
          if (tool) {
            tool.result = cut(contentText(o.content));
            tool.error = o.is_error === true;
          }
          for (const i of st.items) {
            if (i.kind === "perm" && i.toolUse === id && i.answer === "") {
              i.answer = "gone";
            }
          }
        } else if (o?.type === "text") {
          const t = str(o.text);
          if (t.startsWith("[Request interrupted")) {
            st.items.push({ kind: "note", text: "Interrupted." });
          } else {
            st.items.push({ kind: "user", text: t });
          }
        }
      }
      return;
    }
    case "control_request": {
      const r = obj(m.request);
      if (r?.subtype !== "can_use_tool") {
        return;
      }
      endLive(st);
      st.items.push({
        kind: "perm",
        request: str(m.request_id),
        tool: str(r.display_name) || str(r.tool_name),
        description: str(r.description),
        input: r.input,
        toolUse: str(r.tool_use_id),
        answer: "",
      });
      return;
    }
    case "control_cancel_request": {
      // Claude no longer waits for this answer, for example after an interrupt.
      const id = str(m.request_id);
      for (const i of st.items) {
        if (i.kind === "perm" && i.request === id && i.answer === "") {
          i.answer = "gone";
        }
      }
      return;
    }
    case "control_response": {
      const mode = str(obj(obj(m.response)?.response)?.mode);
      if (mode) {
        st.mode = mode;
      }
      return;
    }
    case "result": {
      endLive(st);
      st.busy = false;
      for (const i of st.items) {
        if (i.kind === "perm" && i.answer === "") {
          i.answer = "gone";
        }
      }
      if (m.is_error === true && m.subtype !== "error_during_execution") {
        st.items.push({
          kind: "note",
          text: str(m.result) || `The turn failed: ${str(m.subtype)}.`,
          error: true,
        });
      }
      const cost = typeof m.total_cost_usd === "number" ? ` · $${m.total_cost_usd.toFixed(4)}` : "";
      const secs =
        typeof m.duration_ms === "number" ? `${(m.duration_ms / 1000).toFixed(1)} s` : "";
      if (secs) {
        st.items.push({ kind: "note", text: `${secs}${cost}` });
      }
      return;
    }
  }
}

/** Splits the bytes of a session into lines. A line can span chunks. */
export class LineReader {
  private dec = new TextDecoder();
  private rest = "";

  /** Returns the complete lines in the bytes so far. */
  push(b: Uint8Array): string[] {
    const s = this.rest + this.dec.decode(b, { stream: true });
    const lines = s.split("\n");
    this.rest = lines.pop() ?? "";
    return lines.filter((l) => l !== "");
  }

  reset(): void {
    this.dec = new TextDecoder();
    this.rest = "";
  }
}

/** A short line for a tool call: the path, command or pattern it works on. */
export function toolSummary(name: string, input: unknown): string {
  const o = obj(input) ?? {};
  const pick =
    str(o.file_path) ||
    str(o.notebook_path) ||
    str(o.command) ||
    str(o.pattern) ||
    str(o.url) ||
    str(o.query) ||
    str(o.description) ||
    str(o.prompt);
  const one = pick.split("\n")[0] ?? "";
  return one.length > 160 ? `${one.slice(0, 160)}…` : one || name;
}

/** A part of a message: prose, or a fenced code block. */
export interface Part {
  code: boolean;
  text: string;
}

/** Splits text at ``` fences. An open fence runs to the end. */
export function parts(text: string): Part[] {
  const out: Part[] = [];
  const re = /```[^\n]*\n([\s\S]*?)(?:```|$)/g;
  let at = 0;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    if (m.index > at) {
      out.push({ code: false, text: text.slice(at, m.index) });
    }
    out.push({ code: true, text: (m[1] ?? "").replace(/\n$/, "") });
    at = m.index + m[0].length;
    if (m[0].length === 0) {
      break;
    }
  }
  if (at < text.length) {
    out.push({ code: false, text: text.slice(at) });
  }
  return out.filter((p) => p.code || p.text.trim() !== "");
}

/** The permission modes that the view offers; the guest refuses others. */
export const chatModes = ["default", "acceptEdits", "plan"] as const;

/** The body of POST /api/v1/repos/ID/sessions/N/chat. */
export type ChatCmd =
  | { op: "send"; text: string }
  | { op: "perm"; request: string; allow: boolean; message?: string }
  | { op: "interrupt" }
  | { op: "mode"; mode: string };
