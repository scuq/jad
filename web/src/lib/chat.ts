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
  /** The name to show: the display name of the tool, or its name. */
  tool: string;
  /** The name of the tool, as ExitPlanMode. */
  name: string;
  description: string;
  input: unknown;
  toolUse: string;
  /** Set when answered here, or when the tool result shows the request is done. */
  answer: "" | "allow" | "deny" | "gone";
  /** The answers given here to an AskUserQuestion: question text -> answer. */
  answers?: Record<string, string>;
}

/** One field of the form of an elicitation request. */
export interface ElicitField {
  name: string;
  title: string;
  description: string;
  /** "unsupported" for a type that the card cannot show; the card then offers decline only. */
  type: "string" | "number" | "integer" | "boolean" | "enum" | "multi" | "unsupported";
  /** The values of enum and multi, with the labels to show. */
  options: { value: string; label: string }[];
  required: boolean;
  /** The default value, as the form shows it: a string, "true" or "false", or the values of multi joined by "\n". */
  initial: string;
}

/** An MCP server that asks the user for input (ADR-016). */
export interface ElicitItem {
  kind: "elicit";
  request: string;
  server: string;
  message: string;
  /** form: the fields; url: the user opens url, then accepts. */
  mode: "form" | "url";
  url: string;
  fields: ElicitField[];
  answer: "" | "accept" | "decline" | "cancel" | "gone";
}

/** One MCP server of a chat, as the guest lists it. */
export interface McpServer {
  name: string;
  /** connected, pending, failed, needs-auth, disabled or needs-approval. */
  status: string;
  scope: string;
  transport: string;
  /** The command line of a server on stdio, else the host or the URL. */
  target: string;
  tools: number;
  error: string;
}

/** An LSP plugin that the guest offers for the repo. */
export interface PluginOffer {
  name: string;
  language: string;
  description: string;
}

/** One option of a question of AskUserQuestion. */
export interface QuestionOption {
  label: string;
  description: string;
  /** A mockup or a code snippet to compare, shown as monospace text. */
  preview: string;
}

/** One question of AskUserQuestion. */
export interface Question {
  question: string;
  /** A short label of the question, as Auth method. */
  header: string;
  options: QuestionOption[];
  multiSelect: boolean;
}

/** Returns the questions of the input of an AskUserQuestion request. A
 * question without text is left out: no answer could name it. */
export function questionsOf(input: unknown): Question[] {
  const qs = obj(input)?.questions;
  if (!Array.isArray(qs)) {
    return [];
  }
  const out: Question[] = [];
  for (const q of qs) {
    const o = obj(q);
    const question = str(o?.question);
    if (!o || !question) {
      continue;
    }
    const options: QuestionOption[] = [];
    for (const op of Array.isArray(o.options) ? o.options : []) {
      const x = obj(op);
      const label = str(x?.label);
      if (x && label) {
        options.push({ label, description: str(x.description), preview: str(x.preview) });
      }
    }
    out.push({ question, header: str(o.header), options, multiSelect: o.multiSelect === true });
  }
  return out;
}

/** Returns the answer to one question, as Claude reads it: the picked labels
 * in the order of the options, joined by ", ", and the own text last. "" when
 * nothing is picked or written. */
export function answerText(q: Question, picked: string[], other: string): string {
  const parts = q.options.map((o) => o.label).filter((l) => picked.includes(l));
  const own = other.trim();
  if (own) {
    parts.push(own);
  }
  return parts.join(", ");
}

export interface ToolItem {
  kind: "tool";
  id: string;
  name: string;
  input: unknown;
  result: string | null;
  error: boolean;
  /** The time of the call in ms, when the tool result tells it. */
  ms?: number;
  /** The exit code of a command, when the tool result tells it. */
  exit?: number;
}

/** A file of a message, as a chip: the view never gets its data. */
export interface FileChip {
  name: string;
  mediaType: string;
  size: number;
  kind: "image" | "document";
}

/** An item of the chat, in the order of the output. */
export type ChatItem =
  | { kind: "user"; text: string; files?: FileChip[] }
  | { kind: "text"; text: string; live?: boolean }
  | { kind: "note"; text: string; error?: boolean; usage?: TurnUsage }
  | ToolItem
  | PermItem
  | ElicitItem;

/** An agent that Claude started with the Agent tool, or a workflow. */
export interface AgentInfo {
  /** The id of the Agent tool call; "" for a task that only a task line shows. */
  toolUse: string;
  taskId: string;
  description: string;
  /** The subagent type, as general-purpose. */
  agentType: string;
  /** The model that the call asked for, as haiku; "" when the agent takes the model of the chat. */
  asked: string;
  /** The model that answers, as claude-haiku-5-5; "" until a message of the agent shows it. */
  model: string;
  background: boolean;
  workflow: boolean;
  /** running, completed, failed, stopped or killed, as Claude reports it. */
  status: string;
  tokens: number;
  toolUses: number;
  ms: number;
  summary: string;
}

/** The prompt cache of the main conversation: its lifetime and the time of the last request. */
export interface CacheInfo {
  ttlMs: number;
  at: number;
}

/** A side question (/btw): the guest asks a fork of the conversation, and
 * the answer does not go into the conversation. */
export interface SideQuestion {
  id: number;
  question: string;
  state: "running" | "done" | "failed";
  answer: string;
  error: string;
  cost: number;
}

/** What the chat view shows. */
export interface ChatState {
  items: ChatItem[];
  /** A turn runs: Claude works on a message. */
  busy: boolean;
  mode: string;
  /** The resolved model id, as claude-opus-5-5. */
  model: string;
  /** The model value that the user chose, as sonnet; "" for none. */
  modelValue: string;
  effort: string;
  ultracode: boolean;
  ultracodeAvailable: boolean;
  /** The words of the working line, from the spinnerVerbs setting of Claude. */
  verbs: { mode: "append" | "replace"; words: string[] } | null;
  /** The message that streams now, and the index of its text item. An index,
   * not the item: the view keeps the state in a proxy. */
  live: { msg: string; at: number } | null;
  /** The agents of the chat, in the order they started. */
  agents: AgentInfo[];
  cache: CacheInfo | null;
  /** The conversation was compacted after the last request. */
  compacted: boolean;
  /** The last output lines that are not JSON: what Claude wrote on stderr. */
  stderr: string[];
  /** The version of Claude Code, the plan of the account and the working directory; "" until known. */
  version: string;
  plan: string;
  cwd: string;
  /** The MCP servers; null until the guest lists them. */
  mcp: McpServer[] | null;
  /** The OAuth sign-in that waits for the redirect URL of the user. */
  mcpAuth: { server: string; url: string } | null;
  /** The skills that the session can use, from the init line; null until init. */
  skills: string[] | null;
  pluginOffers: PluginOffer[];
  /** The last plugin install: installing, installed or failed. */
  plugin: { name: string; status: string; error: string } | null;
  /** The side questions, in the order they started. */
  side: SideQuestion[];
}

/** The number of stderr lines that the chat keeps, and the length of one. */
export const stderrMax = 5;
const stderrLineMax = 500;

export function newChat(): ChatState {
  return {
    items: [],
    busy: false,
    mode: "default",
    model: "",
    modelValue: "",
    effort: "",
    ultracode: false,
    verbs: null,
    ultracodeAvailable: false,
    live: null,
    agents: [],
    cache: null,
    compacted: false,
    stderr: [],
    version: "",
    plan: "",
    cwd: "",
    mcp: null,
    mcpAuth: null,
    skills: null,
    pluginOffers: [],
    plugin: null,
    side: [],
  };
}

/** The settings of a chat, as a jad_state line or GET .../chat gives them. */
export interface ChatSettings {
  mode?: unknown;
  model?: unknown;
  model_id?: unknown;
  effort?: unknown;
  ultracode?: unknown;
  ultracode_available?: unknown;
  spinner_mode?: unknown;
  spinner_verbs?: unknown;
  version?: unknown;
  plan?: unknown;
  mcp?: unknown;
  plugin_offers?: unknown;
}

/** Copies the settings of the guest into the state. An empty value keeps the old one. */
export function applySettings(st: ChatState, v: ChatSettings): void {
  st.mode = str(v.mode) || st.mode;
  st.modelValue = str(v.model);
  st.model = str(v.model_id) || st.model;
  st.effort = str(v.effort) || st.effort;
  st.ultracode = v.ultracode === true;
  st.ultracodeAvailable = v.ultracode_available === true;
  st.version = str(v.version) || st.version;
  st.plan = str(v.plan) || st.plan;
  if (Array.isArray(v.mcp)) {
    st.mcp = mcpServers(v.mcp);
  }
  if (Array.isArray(v.plugin_offers)) {
    st.pluginOffers = pluginOffers(v.plugin_offers);
  }
  const words = Array.isArray(v.spinner_verbs)
    ? v.spinner_verbs.filter((w): w is string => typeof w === "string" && w !== "")
    : [];
  st.verbs =
    words.length > 0 ? { mode: v.spinner_mode === "replace" ? "replace" : "append", words } : null;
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
        if (o?.type === "text") {
          return str(o.text);
        }
        if (o?.type === "jad_attachment") {
          return `[${str(o.name) || str(o.kind) || "file"}]`;
        }
        return o?.type === "image" || o?.type === "document" ? `[${o.type}]` : "";
      })
      .filter((t) => t !== "")
      .join("\n");
  }
  return "";
}

function num(v: unknown): number {
  return typeof v === "number" && Number.isFinite(v) ? v : 0;
}

/** The labels of the ops in a jad_error line. */
const opLabels: Record<string, string> = {
  mode: "Mode",
  model: "Model",
  effort: "Effort",
  ultracode: "Ultracode",
  init: "Chat setup",
  settings: "Chat setup",
  interrupt: "Stop",
  mcp: "MCP",
  mcp_status: "MCP",
  mcp_toggle: "MCP on or off",
  mcp_reconnect: "MCP reconnect",
  mcp_auth: "MCP sign-in",
  mcp_callback: "MCP sign-in",
  mcp_approve: "MCP approval",
  mcp_add: "Add MCP server",
  mcp_remove: "Remove MCP server",
  plugin_install: "Plugin install",
};

/** Reads the server list of a jad_mcp line or of the chat state. */
export function mcpServers(v: unknown[]): McpServer[] {
  const out: McpServer[] = [];
  for (const x of v) {
    const o = obj(x);
    if (!o || !str(o.name)) {
      continue;
    }
    out.push({
      name: str(o.name),
      status: str(o.status),
      scope: str(o.scope),
      transport: str(o.transport),
      target: str(o.target),
      tools: num(o.tools),
      error: str(o.error),
    });
  }
  return out;
}

function pluginOffers(v: unknown[]): PluginOffer[] {
  const out: PluginOffer[] = [];
  for (const x of v) {
    const o = obj(x);
    if (o && str(o.name)) {
      out.push({ name: str(o.name), language: str(o.language), description: str(o.description) });
    }
  }
  return out;
}

/** The level of the MCP chip: bad if a server failed, warn if one waits for the user. */
export function mcpLevel(list: McpServer[]): "ok" | "warn" | "bad" {
  if (list.some((s) => s.status === "failed")) {
    return "bad";
  }
  return list.some((s) => s.status === "needs-auth" || s.status === "needs-approval")
    ? "warn"
    : "ok";
}

/** Reads the fields of the requested schema of an elicitation, in the order of property_order. */
export function elicitFields(schema: unknown, order: unknown): ElicitField[] {
  const props = obj(obj(schema)?.properties) ?? {};
  const req = obj(schema)?.required;
  const required = new Set(
    Array.isArray(req) ? req.filter((r): r is string => typeof r === "string") : [],
  );
  const names = Array.isArray(order)
    ? order.filter((n): n is string => typeof n === "string" && n in props)
    : [];
  for (const n of Object.keys(props)) {
    if (!names.includes(n)) {
      names.push(n);
    }
  }
  return names.map((name) => {
    const p = obj(props[name]) ?? {};
    const f: ElicitField = {
      name,
      title: str(p.title) || name,
      description: str(p.description),
      type: "unsupported",
      options: [],
      required: required.has(name),
      initial: "",
    };
    const labels = Array.isArray(p.enumNames) ? p.enumNames : [];
    const choices = (vals: unknown, names: unknown[]): ElicitField["options"] =>
      Array.isArray(vals)
        ? vals
            .filter((x): x is string => typeof x === "string")
            .map((value, i) => ({ value, label: str(names[i]) || value }))
        : [];
    const oneOf = (list: unknown): ElicitField["options"] =>
      Array.isArray(list)
        ? list.flatMap((x) => {
            const o = obj(x);
            return o && typeof o.const === "string"
              ? [{ value: o.const, label: str(o.title) || o.const }]
              : [];
          })
        : [];
    if (p.type === "string" && (Array.isArray(p.enum) || Array.isArray(p.oneOf))) {
      f.type = "enum";
      f.options = Array.isArray(p.enum) ? choices(p.enum, labels) : oneOf(p.oneOf);
    } else if (p.type === "array") {
      const items = obj(p.items);
      f.options = Array.isArray(items?.enum)
        ? choices(items.enum, [])
        : oneOf(items?.anyOf ?? items?.oneOf);
      f.type = f.options.length > 0 ? "multi" : "unsupported";
    } else if (
      p.type === "string" ||
      p.type === "number" ||
      p.type === "integer" ||
      p.type === "boolean"
    ) {
      f.type = p.type;
    }
    const d = p.default;
    if (typeof d === "string" || typeof d === "number" || typeof d === "boolean") {
      f.initial = String(d);
    } else if (Array.isArray(d)) {
      f.initial = d.filter((x) => typeof x === "string").join("\n");
    }
    return f;
  });
}

/**
 * Builds the content of an accept from the values of the form, by field
 * name. It returns an error text if a required field is empty or a number is
 * not a number. An empty optional field is left out.
 */
export function elicitContent(
  fields: ElicitField[],
  values: Record<string, string>,
): Record<string, unknown> | string {
  const out: Record<string, unknown> = {};
  for (const f of fields) {
    const v = values[f.name] ?? f.initial;
    if (f.type === "boolean") {
      out[f.name] = v === "true";
      continue;
    }
    if (f.type === "multi") {
      const list = v.split("\n").filter((x) => x !== "");
      if (list.length === 0 && f.required) {
        return `${f.title}: pick at least one.`;
      }
      if (list.length > 0) {
        out[f.name] = list;
      }
      continue;
    }
    if (v.trim() === "") {
      if (f.required) {
        return `${f.title}: a value is necessary.`;
      }
      continue;
    }
    if (f.type === "number" || f.type === "integer") {
      const n = Number(v);
      if (!Number.isFinite(n) || (f.type === "integer" && !Number.isInteger(n))) {
        return `${f.title}: type ${f.type === "integer" ? "a whole number" : "a number"}.`;
      }
      out[f.name] = n;
      continue;
    }
    if (f.type === "unsupported") {
      return `${f.title}: this form cannot show the field. Decline the request.`;
    }
    out[f.name] = v;
  }
  return out;
}

/** Returns the chip of an attachment block. A raw image or document block,
 * which the guest strips, also gives a chip: its data is never shown. */
function chip(o: Obj | null): FileChip | null {
  if (o?.type === "jad_attachment") {
    const kind = o.kind === "image" ? "image" : "document";
    return {
      kind,
      name: str(o.name) || kind,
      mediaType: str(o.media_type),
      size: num(o.size),
    };
  }
  if (o?.type === "image" || o?.type === "document") {
    const src = obj(o.source);
    const data = str(src?.data);
    return {
      kind: o.type,
      name: str(o.title) || o.type,
      mediaType: str(src?.media_type),
      size: src?.type === "base64" ? Math.floor((data.length * 3) / 4) : data.length,
    };
  }
  return null;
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

/** The longest agent summary that the view keeps. */
const summaryMax = 300;

const agentTasks = ["local_agent", "local_workflow"];

/** Returns the agent of a tool call or task, and makes it when make is set. */
function agentOf(st: ChatState, toolUse: string, taskId: string, make: boolean): AgentInfo | null {
  const a = st.agents.find(
    (x) => (toolUse !== "" && x.toolUse === toolUse) || (taskId !== "" && x.taskId === taskId),
  );
  if (a || !make) {
    return a ?? null;
  }
  st.agents.push({
    toolUse,
    taskId,
    description: "",
    agentType: "",
    asked: "",
    model: "",
    background: false,
    workflow: false,
    status: "running",
    tokens: 0,
    toolUses: 0,
    ms: 0,
    summary: "",
  });
  // The array holds a proxy in the view: return the element from it.
  return st.agents[st.agents.length - 1] ?? null;
}

/** Applies a line of an agent: it updates the agent map, not the chat. */
function agentLine(st: ChatState, parent: string, m: Obj): void {
  if (m.type !== "assistant") {
    return;
  }
  const a = agentOf(st, parent, "", true);
  const msg = obj(m.message);
  if (!a || !msg) {
    return;
  }
  a.model = str(msg.model) || a.model;
  if (a.status === "running" && Array.isArray(msg.content)) {
    a.toolUses += msg.content.filter((b) => obj(b)?.type === "tool_use").length;
  }
}

/** Notes the prompt cache from the usage of a message of the main conversation. */
function noteCache(st: ChatState, m: Obj, msg: Obj | null): void {
  const u = obj(msg?.usage);
  if (!u) {
    return;
  }
  const cc = obj(u.cache_creation);
  let ttl = 0;
  if (num(cc?.ephemeral_1h_input_tokens) > 0) {
    ttl = 3600_000;
  } else if (num(cc?.ephemeral_5m_input_tokens) > 0) {
    ttl = 300_000;
  } else if (num(u.cache_read_input_tokens) > 0) {
    // A cache read keeps the lifetime of the cache. Without a write before
    // it, as after a cut replay, the lifetime is not known.
    ttl = st.cache?.ttlMs ?? 0;
  }
  if (ttl === 0) {
    return;
  }
  const at = Date.parse(str(m.timestamp));
  // A clock of the container that is ahead must not make the cache last longer.
  st.cache = { ttlMs: ttl, at: Number.isFinite(at) ? Math.min(at, Date.now()) : Date.now() };
  st.compacted = false;
}

/** Applies a task line of Claude to the agent map. */
function taskLine(st: ChatState, m: Obj): void {
  const id = str(m.task_id);
  switch (m.subtype) {
    case "task_started": {
      if (!agentTasks.includes(str(m.task_type))) {
        return;
      }
      // background_tasks_changed can come first and know only the task id:
      // the tool call and the task become one agent.
      const tool = str(m.tool_use_id);
      const early = st.agents.findIndex((x) => x.taskId === id && x.toolUse === "");
      if (early >= 0 && tool !== "" && st.agents.some((x) => x.toolUse === tool)) {
        st.agents.splice(early, 1);
      }
      const a = agentOf(st, tool, id, true);
      if (a) {
        a.taskId = id;
        a.toolUse ||= tool;
        a.description ||= cutTo(str(m.description), summaryMax);
        a.agentType ||= str(m.subagent_type);
        a.background = m.is_backgrounded === true;
        a.workflow = m.task_type === "local_workflow";
        a.status = "running";
      }
      return;
    }
    case "task_updated": {
      const a = agentOf(st, "", id, false);
      const status = str(obj(m.patch)?.status);
      if (a && status) {
        a.status = status;
      }
      return;
    }
    case "task_notification": {
      const a = agentOf(st, str(m.tool_use_id), id, false);
      if (!a) {
        return;
      }
      a.status = str(m.status) || a.status;
      // A hand-back of the agent gives its report; a summary that is no
      // report, as "Agent ... finished", does not replace it.
      if (m.summary_is_report === true || a.summary === "") {
        a.summary = cutTo(str(m.summary), summaryMax);
      }
      const u = obj(m.usage);
      if (u) {
        a.tokens = num(u.total_tokens);
        a.toolUses = num(u.tool_uses);
        a.ms = num(u.duration_ms);
      }
      return;
    }
    case "background_tasks_changed": {
      for (const t of Array.isArray(m.tasks) ? m.tasks : []) {
        const o = obj(t);
        if (!o || !agentTasks.includes(str(o.task_type))) {
          continue;
        }
        const a = agentOf(st, "", str(o.task_id), true);
        if (a) {
          a.description ||= cutTo(str(o.description), summaryMax);
          a.agentType ||= str(o.subagent_type);
          a.background = true;
          a.workflow = o.task_type === "local_workflow";
        }
      }
      return;
    }
  }
}

/** The text of the exit banner: the exit code, and a hint when the claude
 * on the path does not know a flag of the chat (ADR-010). */
export function exitText(code: number, stderr: string[]): string {
  const head = `Claude ended with exit code ${code}.`;
  if (stderr.some((l) => l.includes("unknown option"))) {
    return `${head} This Claude Code is too old for the chat. Update Claude Code on the host or in the image, or start a TUI session.`;
  }
  return head;
}

/** The second line of the chat header: the model with its effort, and the plan. */
export function headerLine(st: ChatState, model: ChatModel | null): string {
  const name = model?.display_name || st.model;
  const effort =
    model?.supports_effort === false ? "" : (effortNames[st.effort] ?? "").toLowerCase();
  const left = name && effort ? `${name} with ${effort} effort` : name;
  return [left, st.plan].filter((s) => s !== "").join(" · ");
}

/** The parts of the second line of the chat header: model, effort and plan; "" when unknown. */
export function headerParts(
  st: ChatState,
  model: ChatModel | null,
): { model: string; effort: string; plan: string } {
  return {
    model: model?.display_name || st.model,
    effort: model?.supports_effort === false ? "" : (effortNames[st.effort] ?? "").toLowerCase(),
    plan: st.plan,
  };
}

/**
 * Gives the first lines of the output of a failed tool call for its collapsed row.
 * It removes the line "Exit code N", because the row shows the exit code.
 * more is true if the output has more lines.
 */
export function errorPreview(result: string, lines = 2): { text: string; more: boolean } {
  const all = result.replace(/^\s*Exit code -?\d+[ \t]*(\r?\n|$)/, "").split(/\r?\n/);
  while (all.length > 0 && (all[0] ?? "").trim() === "") {
    all.shift();
  }
  while (all.length > 0 && (all.at(-1) ?? "").trim() === "") {
    all.pop();
  }
  return { text: all.slice(0, lines).join("\n"), more: all.length > lines };
}

/** Takes the time and the exit code of a tool call from its tool_use_result. */
function toolFacts(t: ToolItem, r: Obj | null): void {
  const ms = num(r?.durationMs) || num(r?.duration_ms);
  if (ms > 0) {
    t.ms = ms;
  }
  const code = r?.exitCode ?? r?.exit_code ?? r?.returnCode;
  if (typeof code === "number" && Number.isInteger(code)) {
    t.exit = code;
  } else if (t.name === "Bash" && t.error) {
    const m = /^Exit code (\d+)/m.exec(t.result ?? "");
    if (m) {
      t.exit = Number(m[1]);
    }
  }
}

/** Gives each agent that still runs the status: all agents, or the foreground ones only. */
export function endAgents(st: ChatState, all: boolean, status: string): void {
  for (const a of st.agents) {
    if (a.status === "running" && (all || (!a.background && !a.workflow))) {
      a.status = status;
    }
  }
}

function cutTo(s: string, n: number): string {
  return s.length > n ? `${s.slice(0, n)}…` : s;
}

/** A line of Claude that only tells the model about a task: the agent map shows it. */
function taskNotice(t: string): boolean {
  return t.trimStart().startsWith("<task-notification>");
}

/** The output of a local command, such as /model, that Claude Code echoes. */
const localOut = /^\s*<local-command-(stdout|stderr)>([\s\S]*)<\/local-command-\1>\s*$/;

/** The echo of a local command that the user typed. */
const localEcho = /^\s*<command-(name|message|args)>/;

/**
 * Tells if t is a line that Claude Code adds for a local command. If so,
 * shows its output as a note and the chat shows no bubble. A local command
 * starts no turn.
 */
function localCommand(st: ChatState, t: string): boolean {
  if (localEcho.test(t)) {
    return true;
  }
  const m = localOut.exec(t);
  if (!m) {
    return false;
  }
  const text = (m[2] ?? "")
    // biome-ignore lint/suspicious/noControlCharactersInRegex: ANSI color codes start with ESC.
    .replace(/\x1b\[[0-9;]*m/g, "")
    .replaceAll("`", "")
    .trim();
  if (text === "") {
    return true;
  }
  const model = /^Set model to (.+?) \(([^()\s]+)\)$/.exec(text);
  if (model) {
    st.model = model[2] ?? st.model;
    st.items.push({ kind: "note", text: `Model: ${model[1]} (${model[2]})` });
    return true;
  }
  st.items.push({ kind: "note", text, ...(m[1] === "stderr" ? { error: true } : {}) });
  return true;
}

/** Handles a user line that Claude made itself, as a task notice or the
 * hand-back of an agent (its origin tells). Returns false for a line of the user. */
function systemTurn(st: ChatState, m: Obj, past: boolean): boolean {
  const o = obj(m.origin);
  const kind = str(o?.kind);
  if (!o || kind === "" || kind === "user" || kind === "human") {
    return false;
  }
  if (o.handback === true) {
    const a = agentOf(st, "", str(o.senderTaskId) || str(o.from), false);
    const report = str(o.handbackReportText);
    if (a && report) {
      a.summary = cutTo(report, summaryMax);
    }
  }
  // The line starts a turn of Claude, but the chat shows no bubble.
  st.busy ||= !past;
  return true;
}

/** Text at the start of the body of a skill that Claude Code sends. */
const skillMark = "Base directory for this skill:";

/**
 * Tells if t is the body of a skill that Claude Code sends after the Skill
 * tool. If so, adds t to the result of the last Skill row, which the chat
 * shows closed, and the chat shows no bubble.
 */
function skillBody(st: ChatState, m: Obj, t: string): boolean {
  const marked = t.startsWith(skillMark);
  const last = st.items.at(-1);
  if (
    marked ||
    ((m.isSynthetic === true || m.isMeta === true) &&
      last?.kind === "tool" &&
      last.name === "Skill")
  ) {
    for (let i = st.items.length - 1; i >= 0; i--) {
      const it = st.items[i];
      if (it?.kind === "tool" && it.name === "Skill") {
        it.result = cut(it.result ? `${it.result}\n\n${t}` : t);
        break;
      }
    }
    return true;
  }
  return false;
}

/** Applies one output line to the state. A line that is not JSON is skipped. */
export function applyLine(st: ChatState, line: string): void {
  let v: unknown;
  try {
    v = JSON.parse(line);
  } catch {
    // Text on stderr, or the cut start of a replay: that ends with "}".
    const t = line.trim();
    if (t !== "" && !t.endsWith("}")) {
      st.stderr.push(cutTo(t, stderrLineMax));
      st.stderr.splice(0, st.stderr.length - stderrMax);
    }
    return;
  }
  const m = obj(v);
  if (!m) {
    return;
  }
  // The lines of an agent go to the agent map; the chat shows its tool call.
  const parent = str(m.parent_tool_use_id);
  if (parent !== "" && (m.type === "assistant" || m.type === "user" || m.type === "stream_event")) {
    agentLine(st, parent, m);
    return;
  }
  switch (m.type) {
    case "system": {
      if (str(m.subtype).startsWith("task_") || m.subtype === "background_tasks_changed") {
        taskLine(st, m);
      } else if (m.subtype === "compact_boundary") {
        st.cache = null;
        st.compacted = true;
      } else if (m.subtype === "init") {
        st.model = str(m.model) || st.model;
        st.mode = str(m.permissionMode) || st.mode;
        st.version = str(m.claude_code_version) || st.version;
        st.cwd = str(m.cwd) || st.cwd;
        if (Array.isArray(m.skills)) {
          st.skills = m.skills.filter((k): k is string => typeof k === "string" && k !== "");
        }
      } else if (m.subtype === "status") {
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
      noteCache(st, m, msg);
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
          if (o.name === "Agent" || o.name === "Task") {
            const inp = obj(o.input) ?? {};
            const a = agentOf(st, str(o.id), "", true);
            if (a) {
              a.description ||= cutTo(str(inp.description), summaryMax);
              a.agentType ||= str(inp.subagent_type);
              a.asked = str(inp.model);
              a.background = inp.run_in_background === true;
              if (m.jad_history === true) {
                // A past chat has no task lines: its agents ended long ago.
                a.status = "ended";
              }
            }
          }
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
      const past = m.jad_history === true;
      if (systemTurn(st, m, past)) {
        return;
      }
      if (typeof c === "string") {
        if (skillBody(st, m, c)) {
          return;
        }
        if (localCommand(st, c)) {
          return;
        }
        if (taskNotice(c)) {
          // The notice starts a turn of Claude, but the chat shows no bubble.
          st.busy ||= !past;
          return;
        }
        st.items.push({ kind: "user", text: c });
        st.busy ||= !past;
        return;
      }
      const texts: string[] = [];
      const files: FileChip[] = [];
      for (const b of Array.isArray(c) ? c : []) {
        const o = obj(b);
        if (o?.type === "tool_result") {
          const id = str(o.tool_use_id);
          const tool = st.items.find((i): i is ToolItem => i.kind === "tool" && i.id === id);
          if (tool) {
            tool.result = cut(contentText(o.content));
            tool.error = o.is_error === true;
            // tool_use_result belongs to the message: it tells only about a single result.
            const results = (c as unknown[]).filter((x) => obj(x)?.type === "tool_result").length;
            if (results === 1) {
              toolFacts(tool, obj(m.tool_use_result));
            }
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
          } else if (taskNotice(t)) {
            st.busy ||= !past;
          } else if (skillBody(st, m, t)) {
            // The text goes into the Skill row.
          } else if (localCommand(st, t)) {
            // The output shows as a note.
          } else {
            texts.push(t);
          }
        } else {
          const f = chip(o);
          if (f) {
            files.push(f);
          }
        }
      }
      if (texts.length > 0 || files.length > 0) {
        st.items.push({
          kind: "user",
          text: texts.join("\n\n"),
          ...(files.length > 0 ? { files } : {}),
        });
        st.busy ||= !past;
      }
      return;
    }
    case "control_request": {
      const r = obj(m.request);
      if (r?.subtype === "elicitation") {
        endLive(st);
        st.items.push({
          kind: "elicit",
          request: str(m.request_id),
          server: str(r.mcp_server_name),
          message: str(r.message),
          mode: r.mode === "url" ? "url" : "form",
          url: str(r.url),
          fields: elicitFields(r.requested_schema, r.property_order),
          answer: "",
        });
        return;
      }
      if (r?.subtype !== "can_use_tool") {
        return;
      }
      endLive(st);
      st.items.push({
        kind: "perm",
        request: str(m.request_id),
        tool: str(r.display_name) || str(r.tool_name),
        name: str(r.tool_name),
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
        if ((i.kind === "perm" || i.kind === "elicit") && i.request === id && i.answer === "") {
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
    case "jad_state":
      applySettings(st, m);
      return;
    case "jad_mcp":
      st.mcp = mcpServers(Array.isArray(m.servers) ? m.servers : []);
      if (
        st.mcpAuth &&
        st.mcp.some((s) => s.name === st.mcpAuth?.server && s.status === "connected")
      ) {
        st.mcpAuth = null;
      }
      return;
    case "jad_mcp_auth":
      if (str(m.url).startsWith("https://")) {
        st.mcpAuth = { server: str(m.server), url: str(m.url) };
      }
      return;
    case "jad_plugins":
      st.pluginOffers = pluginOffers(Array.isArray(m.offers) ? m.offers : []);
      return;
    case "jad_plugin":
      st.plugin = { name: str(m.name), status: str(m.status), error: str(m.error) };
      return;
    case "jad_btw": {
      const id = num(m.id);
      const state = m.state === "done" || m.state === "failed" ? m.state : "running";
      const q: SideQuestion = {
        id,
        question: str(m.question),
        state,
        answer: str(m.answer),
        error: str(m.error),
        cost: num(m.cost_usd),
      };
      const at = st.side.findIndex((s) => s.id === id);
      if (at >= 0) {
        st.side[at] = q;
      } else {
        st.side.push(q);
      }
      return;
    }
    case "jad_error": {
      const op = str(m.op);
      st.items.push({ kind: "note", text: `${opLabels[op] ?? op}: ${str(m.error)}`, error: true });
      return;
    }
    case "jad_skipped":
      st.items.push({
        kind: "note",
        text: `A line of ${num(m.bytes)} bytes was too long to show.`,
      });
      return;
    case "jad_history": {
      if (m.phase === "begin") {
        st.items.push({ kind: "note", text: `Resumed chat: ${str(m.title) || "Past chat"}` });
        const n = num(m.dropped);
        if (n > 0) {
          st.items.push({ kind: "note", text: `${n} earlier messages are not shown.` });
        }
      } else if (m.phase === "end") {
        endAgents(st, true, "ended");
        endLive(st);
        st.busy = false;
      }
      return;
    }
    case "result": {
      endLive(st);
      st.busy = false;
      // A foreground agent ends with its turn.
      endAgents(st, false, "stopped");
      for (const i of st.items) {
        if ((i.kind === "perm" || i.kind === "elicit") && i.answer === "") {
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
        const u = obj(m.usage);
        const n = (k: string): number => (typeof u?.[k] === "number" ? (u[k] as number) : 0);
        st.items.push({
          kind: "note",
          text: `${secs}${cost}`,
          usage: {
            secs,
            cost: typeof m.total_cost_usd === "number" ? m.total_cost_usd : undefined,
            tokens: u
              ? {
                  in:
                    n("input_tokens") +
                    n("cache_creation_input_tokens") +
                    n("cache_read_input_tokens"),
                  out: n("output_tokens"),
                }
              : undefined,
            ...(u
              ? {
                  detail: {
                    input: n("input_tokens"),
                    cacheWrite: n("cache_creation_input_tokens"),
                    cacheRead: n("cache_read_input_tokens"),
                    output: n("output_tokens"),
                    ...(typeof m.duration_api_ms === "number" ? { apiMs: m.duration_api_ms } : {}),
                    ...(typeof m.num_turns === "number" ? { turns: m.num_turns } : {}),
                  },
                }
              : {}),
          },
        });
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

/** The permission modes that the view offers; the guest refuses others (ADR-011). */
export const chatModes = ["default", "acceptEdits", "plan", "auto"] as const;

/** The name and the description of each mode, as the menu shows them. */
export const modeInfo: Record<string, { name: string; desc: string }> = {
  default: { name: "Manual", desc: "Asks before edits and most commands" },
  acceptEdits: { name: "Accept edits", desc: "Edits and deletes project files without asking" },
  plan: { name: "Plan", desc: "Explores and presents a plan before editing" },
  auto: { name: "Auto", desc: "Runs what it judges lower-risk, blocks the rest, rarely asks" },
};

/** Returns the mode after m for Shift+Tab. An unknown mode goes to default. */
export function nextMode(m: string): string {
  const i = (chatModes as readonly string[]).indexOf(m);
  return i < 0 ? "default" : (chatModes[(i + 1) % chatModes.length] ?? "default");
}

/** Returns the mode for Alt+P: auto from plan, else plan. */
export function planAuto(m: string): string {
  return m === "plan" ? "auto" : "plan";
}

/** The effort levels, from the least to the most. */
export const efforts = ["low", "medium", "high", "xhigh", "max"] as const;

export const effortNames: Record<string, string> = {
  low: "Low",
  medium: "Medium",
  high: "High",
  xhigh: "Extra high",
  max: "Max",
};

/** The limits of the attachments of one message; the guest checks them too. */
export const filesMax = 8;
export const filesBytesMax = 512 * 1024;
export const textMax = 256 * 1024;
export const imageTypes = ["image/png", "image/jpeg", "image/gif", "image/webp"];

/** A model that claude offers, as GET .../chat gives it. */
export interface ChatModel {
  value: string;
  resolved_model: string;
  display_name: string;
  description: string;
  supports_effort: boolean;
  effort_levels?: string[];
  supports_auto_mode: boolean;
  overflow?: boolean;
}

/** The settings of a chat and its models, as GET /api/v1/repos/ID/sessions/N/chat gives them. */
export interface ChatInfo {
  mode: string;
  model: string;
  model_id: string;
  effort: string;
  ultracode: boolean;
  ultracode_available: boolean;
  spinner_mode?: string;
  spinner_verbs?: string[];
  models: ChatModel[];
  claude_id?: string;
}

/** A past chat, as GET /api/v1/repos/ID/chats gives it. */
export interface ChatPast {
  id: string;
  title: string;
  created: number;
  updated: number;
  size: number;
  branch?: string;
  /** The session that runs this chat now. */
  open?: number;
}

/** A file of a send command. data is base64. */
export interface ChatFileUp {
  name: string;
  media_type: string;
  data: string;
}

/** The body of POST /api/v1/repos/ID/sessions/N/chat. */
export type ChatCmd =
  | { op: "send"; text: string; files?: ChatFileUp[] }
  | {
      op: "perm";
      request: string;
      allow: boolean;
      message?: string;
      answers?: Record<string, string>;
    }
  | { op: "interrupt" }
  | { op: "mode"; mode: string }
  | { op: "model"; model: string }
  | { op: "effort"; effort: string }
  | { op: "ultracode"; on: boolean }
  | { op: "mcp_status" }
  | { op: "mcp_toggle"; server: string; on: boolean }
  | { op: "mcp_reconnect" | "mcp_auth" | "mcp_approve" | "mcp_remove"; server: string }
  | { op: "mcp_callback"; server: string; url: string }
  | { op: "mcp_add"; mcp: McpAdd }
  | {
      op: "elicit";
      request: string;
      action: "accept" | "decline" | "cancel";
      content?: Record<string, unknown>;
    }
  | { op: "plugin_install"; plugin: string }
  | { op: "btw"; text: string };

/**
 * Returns the question of a message that starts with /btw, or null for
 * another message. A /btw without a question returns "".
 */
export function btwQuestion(text: string): string | null {
  const m = /^\/btw(?:\s+([\s\S]*))?$/.exec(text.trim());
  return m ? (m[1] ?? "").trim() : null;
}

/** A message that the guest took and that Claude did not show yet. */
export interface PendingSend {
  text: string;
  /** The number of user messages in the chat when it was sent. */
  after: number;
}

/**
 * Returns the sent messages that Claude did not show yet. Claude shows a
 * message when it reads it, so a message waits while a turn runs. A later
 * user message with the same text takes one pending message. Claude can
 * join messages that wait into one, so a message that contains the text
 * takes it too.
 */
export function stillPending(pending: PendingSend[], items: ChatItem[]): PendingSend[] {
  if (pending.length === 0) {
    return pending;
  }
  const users = items.filter((i): i is Extract<ChatItem, { kind: "user" }> => i.kind === "user");
  const used = new Set<number>();
  const out = pending.filter((p) => {
    for (let k = p.after; k < users.length; k++) {
      const u = users[k];
      if (!used.has(k) && u && (u.text === p.text || (p.text !== "" && u.text.includes(p.text)))) {
        if (u.text === p.text) {
          used.add(k);
        }
        return false;
      }
    }
    return true;
  });
  return out.length === pending.length ? pending : out;
}

/** Returns the number of user messages in items. */
export function userCount(items: ChatItem[]): number {
  return items.filter((i) => i.kind === "user").length;
}

/** A new MCP server, as the guest takes it. */
export interface McpAdd {
  name: string;
  scope: "local" | "user" | "project";
  transport: "stdio" | "http" | "sse";
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  url?: string;
  headers?: Record<string, string>;
}

/** Reads lines of the form KEY=value (sep "=") or Name: value (sep ":"). It returns an error text for a bad line. */
export function pairs(text: string, sep: "=" | ":"): Record<string, string> | string {
  const out: Record<string, string> = {};
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (line === "") {
      continue;
    }
    const i = line.indexOf(sep);
    if (i <= 0) {
      return `"${line}" has no ${sep === "=" ? "KEY=value" : "Name: value"} form.`;
    }
    out[line.slice(0, i).trim()] = line.slice(i + 1).trim();
  }
  return out;
}

/** Returns the model of the chat: the value that the user chose, else the
 * first model that resolves to the model id. Null when none matches. */
export function currentModel(st: ChatState, models: ChatModel[]): ChatModel | null {
  if (st.modelValue) {
    return models.find((m) => m.value === st.modelValue) ?? null;
  }
  return models.find((m) => m.resolved_model === st.model) ?? null;
}

function startsWith(b: Uint8Array, magic: string): boolean {
  if (b.length < magic.length) {
    return false;
  }
  for (let i = 0; i < magic.length; i++) {
    if (b[i] !== magic.charCodeAt(i)) {
      return false;
    }
  }
  return true;
}

/** Returns the media type to send a file as, or null when it cannot be attached. */
export function classify(name: string, type: string, bytes: Uint8Array): string | null {
  if (imageTypes.includes(type)) {
    return type;
  }
  if (type === "application/pdf" || (/\.pdf$/i.test(name) && startsWith(bytes, "%PDF-"))) {
    return "application/pdf";
  }
  if (bytes.includes(0)) {
    return null;
  }
  try {
    new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    return "text/plain";
  } catch {
    return null;
  }
}

/** Returns why files of these sizes cannot be sent, or "" when they can. */
export function checkFiles(sizes: number[]): string {
  if (sizes.length > filesMax) {
    return `At most ${filesMax} files can be attached.`;
  }
  if (sizes.reduce((a, b) => a + b, 0) > filesBytesMax) {
    return "Attachments are larger than 512 KB in total.";
  }
  if (sizes.some((n) => n === 0)) {
    return "A file is empty.";
  }
  return "";
}

/**
 * The most bytes that the JSON of one send may take: under one guest frame,
 * and under one output line when Claude echoes the message.
 */
export const sendMax = 900 * 1024;

/**
 * Returns the bytes that a send of this text and files of these sizes takes
 * as JSON in the daemon. Go escapes <, > and & as \u003c, and the files go as
 * base64. Each file adds room for its name and its keys.
 */
export function sendSize(text: string, sizes: number[]): number {
  let n = 0;
  for (const ch of text) {
    const c = ch.codePointAt(0) ?? 0;
    if (ch === "<" || ch === ">" || ch === "&" || c === 0x2028 || c === 0x2029) {
      n += 6;
    } else if (ch === '"' || ch === "\\" || ch === "\n" || ch === "\r" || ch === "\t") {
      n += 2;
    } else if (c < 0x20) {
      n += 6;
    } else {
      n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
    }
  }
  for (const s of sizes) {
    n += Math.ceil(s / 3) * 4 + 400;
  }
  return n;
}

/**
 * Returns a file name that the guest takes: control characters, / and \
 * become _, and the name is cut to 255 bytes of UTF-8. The extension stays.
 */
export function safeName(name: string): string {
  let s = [...name]
    .map((ch) => {
      const c = ch.codePointAt(0) ?? 0;
      return c < 0x20 || c === 0x7f || ch === "/" || ch === "\\" ? "_" : ch;
    })
    .join("");
  const enc = new TextEncoder();
  if (enc.encode(s).length > 255) {
    const dot = s.lastIndexOf(".");
    const ext = dot > 0 && s.length - dot <= 16 ? s.slice(dot) : "";
    const base = [...s.slice(0, s.length - ext.length)];
    while (base.length > 0 && enc.encode(base.join("") + ext).length > 255) {
      base.pop();
    }
    s = base.join("") + ext;
  }
  return s || "file";
}

/** Returns the base64 of the bytes. */
export function toBase64(b: Uint8Array): string {
  let s = "";
  for (let i = 0; i < b.length; i += 0x8000) {
    s += String.fromCharCode(...b.subarray(i, i + 0x8000));
  }
  return btoa(s);
}

/** Returns a short relative time, as "5 min ago", for Unix seconds. */
export function ago(secs: number, nowMs: number): string {
  const d = Math.max(0, Math.floor(nowMs / 1000 - secs));
  if (secs <= 0) {
    return "";
  }
  if (d < 60) {
    return "just now";
  }
  if (d < 3600) {
    return `${Math.floor(d / 60)} min ago`;
  }
  if (d < 86400) {
    return `${Math.floor(d / 3600)} h ago`;
  }
  const days = Math.floor(d / 86400);
  return days === 1 ? "yesterday" : `${days} days ago`;
}

/** Returns a size in KB, as "12 KB". */
export function kb(n: number): string {
  return `${Math.max(1, Math.round(n / 1024))} KB`;
}

/** What the view says about the prompt cache. */
export type CacheState =
  | { kind: "unknown" }
  | { kind: "warm"; minutesLeft: number }
  | { kind: "cold"; idleMs: number; compacted: boolean };

/** Returns the state of the prompt cache at the time now. */
export function cacheState(c: CacheInfo | null, compacted: boolean, now: number): CacheState {
  if (compacted) {
    return { kind: "cold", idleMs: 0, compacted: true };
  }
  if (!c) {
    return { kind: "unknown" };
  }
  const left = c.at + c.ttlMs - now;
  if (left > 0) {
    const max = Math.round(c.ttlMs / 60_000);
    return { kind: "warm", minutesLeft: Math.min(max, Math.max(1, Math.ceil(left / 60_000))) };
  }
  return { kind: "cold", idleMs: now - c.at, compacted: false };
}

/** A sentence about the prompt cache, for a tooltip. */
export function cacheText(s: CacheState): string {
  switch (s.kind) {
    case "warm":
      return `Prompt cache warm, about ${s.minutesLeft} min left. A message now reads the conversation from the cache.`;
    case "cold":
      return s.compacted
        ? "The conversation was compacted: the prompt cache does not cover it."
        : `Prompt cache likely expired (idle ${idle(s.idleMs)}). The next message writes the conversation to the cache again.`;
    default:
      return "";
  }
}

function idle(ms: number): string {
  const m = Math.floor(ms / 60_000);
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min`;
}

/** The model of an agent as the view shows it. */
export function agentModel(a: AgentInfo, chatModel: string): string {
  if (a.model) {
    return a.asked && !a.model.includes(a.asked) ? `${a.model} (asked ${a.asked})` : a.model;
  }
  if (a.asked) {
    return a.asked;
  }
  return a.workflow ? "" : chatModel ? `${chatModel} (as the chat)` : "the model of the chat";
}

/** The time, cost, and tokens of one turn, from its result line. */
export interface TurnUsage {
  secs: string;
  cost?: number;
  /** The input tokens count the cache writes and reads too. */
  tokens?: { in: number; out: number };
  detail?: UsageDetail;
}

/** The token counts of a turn as the result line gives them, for the tooltip. */
export interface UsageDetail {
  input: number;
  cacheWrite: number;
  cacheRead: number;
  output: number;
  apiMs?: number;
  turns?: number;
}

/** The pieces of the line under a turn: time, tokens in, tokens out. "" for a missing value. */
export function turnStats(u: TurnUsage): { secs: string; up: string; down: string } {
  return {
    secs: u.secs.replace(" ", ""),
    up: u.tokens ? count(u.tokens.in) : "",
    down: u.tokens ? count(u.tokens.out) : "",
  };
}

/** The tooltip of the line under a turn: each value that the result line gave. */
export function turnTitle(u: TurnUsage): string {
  const out = [
    `Time ${u.secs}${u.detail?.apiMs !== undefined ? ` (API ${(u.detail.apiMs / 1000).toFixed(1)} s)` : ""}`,
  ];
  const d = u.detail;
  if (d) {
    out.push(`Input ${count(d.input + d.cacheWrite + d.cacheRead)} tokens`);
    out.push(
      `  new ${count(d.input)} · cache write ${count(d.cacheWrite)} · cache read ${count(d.cacheRead)}`,
    );
    out.push(`Output ${count(d.output)} tokens`);
  } else if (u.tokens) {
    out.push(`Input ${count(u.tokens.in)} tokens`, `Output ${count(u.tokens.out)} tokens`);
  }
  if (u.cost !== undefined) {
    out.push(`Cost $${u.cost.toFixed(4)}`);
  }
  if (d?.turns !== undefined) {
    out.push(`Requests ${d.turns}`);
  }
  return out.join("\n");
}

/** What the line under a turn shows besides the time. */
export type UsageShow = "tokens" | "cost";

function count(n: number): string {
  return n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n);
}

/**
 * The line under a turn, as "27.5 s · 45.2k in · 1.3k out" or as
 * "27.5 s · $0.1821". It falls back to the other value if one is missing.
 */
export function turnText(u: TurnUsage, show: UsageShow): string {
  const tokens = u.tokens ? ` · ${count(u.tokens.in)} in · ${count(u.tokens.out)} out` : "";
  const cost = u.cost !== undefined ? ` · $${u.cost.toFixed(4)}` : "";
  return u.secs + (show === "tokens" ? tokens || cost : cost || tokens);
}

/** A short line with the usage of an agent, as "18.3k tokens · 2 tools · 1.2 s". */
export function agentUsage(a: AgentInfo): string {
  const out: string[] = [];
  if (a.tokens > 0) {
    out.push(a.tokens >= 1000 ? `${(a.tokens / 1000).toFixed(1)}k tokens` : `${a.tokens} tokens`);
  }
  if (a.toolUses > 0) {
    out.push(`${a.toolUses} ${a.toolUses === 1 ? "tool" : "tools"}`);
  }
  if (a.ms > 0) {
    out.push(a.ms >= 60_000 ? `${Math.round(a.ms / 60_000)} min` : `${(a.ms / 1000).toFixed(1)} s`);
  }
  return out.join(" · ");
}

/**
 * The words of the working line; the chat picks one for each turn. The list
 * has the spinner verbs of Claude Code from v2.1.42 to v2.1.337, from
 * github.com/beingcognitive/claude-code-spinner and
 * github.com/jaehongpark-agent/claude-code-spinner-verbs, and the words of jad.
 */
export const workVerbs = [
  "Accomplishing",
  "Actioning",
  "Actualizing",
  "Architecting",
  "Baking",
  "Beaming",
  "Beboppin'",
  "Befuddling",
  "Billowing",
  "Blanching",
  "Bloviating",
  "Boogieing",
  "Boondoggling",
  "Booping",
  "Bootstrapping",
  "Brewing",
  "Bunning",
  "Burrowing",
  "Calculating",
  "Canoodling",
  "Caramelizing",
  "Cascading",
  "Catapulting",
  "Cerebrating",
  "Channeling",
  "Chewing",
  "Choreographing",
  "Churning",
  "Clauding",
  "Coalescing",
  "Cogitating",
  "Combobulating",
  "Composing",
  "Computing",
  "Concocting",
  "Conjuring",
  "Considering",
  "Contemplating",
  "Cooking",
  "Crafting",
  "Creating",
  "Crunching",
  "Crystallizing",
  "Cultivating",
  "Deciphering",
  "Deliberating",
  "Determining",
  "Dilly-dallying",
  "Discombobulating",
  "Doing",
  "Doodling",
  "Drizzling",
  "Ebbing",
  "Effecting",
  "Elucidating",
  "Embellishing",
  "Enchanting",
  "Envisioning",
  "Evaporating",
  "Fermenting",
  "Fiddle-faddling",
  "Fiddling",
  "Finagling",
  "Flambéing",
  "Flibbertigibbeting",
  "Flowing",
  "Flummoxing",
  "Fluttering",
  "Forging",
  "Forming",
  "Frolicking",
  "Frosting",
  "Gallivanting",
  "Galloping",
  "Garnishing",
  "Generating",
  "Germinating",
  "Gesticulating",
  "Gitifying",
  "Grooving",
  "Gusting",
  "Harmonizing",
  "Hashing",
  "Hatching",
  "Herding",
  "Honking",
  "Hullaballooing",
  "Hyperspacing",
  "Ideating",
  "Imagining",
  "Improvising",
  "Incubating",
  "Inferring",
  "Infusing",
  "Ionizing",
  "Jitterbugging",
  "Juggling",
  "Julienning",
  "Kerfuffling",
  "Kneading",
  "Leavening",
  "Levitating",
  "Lollygagging",
  "Manifesting",
  "Marinating",
  "Meandering",
  "Metamorphosing",
  "Misting",
  "Moonwalking",
  "Moseying",
  "Mulling",
  "Musing",
  "Mustering",
  "Nebulizing",
  "Nesting",
  "Newspapering",
  "Noodling",
  "Nucleating",
  "Onioning",
  "Orbiting",
  "Orchestrating",
  "Osmosing",
  "Perambulating",
  "Percolating",
  "Perusing",
  "Philosophizing",
  "Photosynthesizing",
  "Polishing",
  "Pollinating",
  "Pondering",
  "Pontificating",
  "Pouncing",
  "Precipitating",
  "Prestidigitating",
  "Processing",
  "Proofing",
  "Propagating",
  "Puttering",
  "Puzzling",
  "Quantumizing",
  "Razzle-dazzling",
  "Razzmatazzing",
  "Recombobulating",
  "Reticulating",
  "Roosting",
  "Ruminating",
  "Sautéing",
  "Scampering",
  "Scheming",
  "Schlepping",
  "Scurrying",
  "Seasoning",
  "Shenaniganing",
  "Shimmying",
  "Simmering",
  "Skedaddling",
  "Sketching",
  "Slithering",
  "Smooshing",
  "Sock-hopping",
  "Spelunking",
  "Spinning",
  "Sprouting",
  "Stewing",
  "Sublimating",
  "Swirling",
  "Swooping",
  "Symbioting",
  "Synthesizing",
  "Tempering",
  "Thinking",
  "Thundering",
  "Tinkering",
  "Tomfoolering",
  "Topsy-turvying",
  "Transfiguring",
  "Transmogrifying",
  "Transmuting",
  "Twisting",
  "Undulating",
  "Unfurling",
  "Unraveling",
  "Untangling",
  "Vibing",
  "Waddling",
  "Wandering",
  "Warping",
  "Whatchamacalliting",
  "Whirlpooling",
  "Whirring",
  "Whisking",
  "Whittling",
  "Wibbling",
  "Working",
  "Wrangling",
  "Zesting",
  "Zigzagging",
] as const;

/**
 * Returns a word for the working line; r is a number from 0 up to 1. The
 * spinnerVerbs setting of Claude adds its words to the list or replaces it.
 */
export function workVerb(r: number = Math.random(), verbs: ChatState["verbs"] = null): string {
  const list: readonly string[] = !verbs
    ? workVerbs
    : verbs.mode === "replace"
      ? verbs.words
      : [...workVerbs, ...verbs.words];
  return list[Math.min(Math.floor(r * list.length), list.length - 1)] ?? "Working";
}

/** The name that a tool row shows for a tool. */
export const toolLabels: Record<string, string> = {
  Bash: "Run",
  BashOutput: "Output",
  KillShell: "Stop shell",
  Read: "Read",
  Write: "Write",
  Edit: "Edit",
  MultiEdit: "Edit",
  NotebookEdit: "Edit notebook",
  Glob: "Find files",
  Grep: "Search",
  WebFetch: "Fetch",
  WebSearch: "Web search",
  Agent: "Agent",
  Task: "Agent",
  TodoWrite: "Update todos",
  ExitPlanMode: "Plan",
  AskUserQuestion: "Question",
  Skill: "Skill",
};

/** The name of a tool as a row shows it: a known label, or the name. */
export function toolLabel(name: string): string {
  if (name.startsWith("mcp__")) {
    const [, server, tool] = name.split("__");
    return `${tool || name} (${server ?? "mcp"})`;
  }
  return toolLabels[name] ?? name;
}

/** What the collapsed row of a tool call shows before its summary. */
export interface ToolHead {
  /** The tool label; "" when the summary names the operation. */
  label: string;
  /** Show the icon of the tool. */
  icon: boolean;
  /** Show the summary in the code font. */
  code: boolean;
}

/**
 * Returns the head of a tool row. A shell command needs no label and no
 * icon, and an agent keeps its icon but not the label Agent. A call with no
 * summary keeps its label.
 */
export function toolHead(name: string, summary: string): ToolHead {
  if (summary === "" || summary === name) {
    return { label: toolLabel(name), icon: true, code: false };
  }
  if (name === "Bash") {
    return { label: "", icon: false, code: true };
  }
  if (name === "Agent" || name === "Task") {
    return { label: "", icon: true, code: false };
  }
  return { label: toolLabel(name), icon: true, code: true };
}

/** Tools that a row never groups with the next one. */
const ungrouped = new Set(["Agent", "Task", "AskUserQuestion", "ExitPlanMode", "TodoWrite"]);

/** A row of the chat: one item, or a run of tool calls of one tool. */
export type ChatRow =
  { kind: "item"; at: number } | { kind: "group"; at: number; name: string; ats: number[] };

/**
 * Builds the rows of the chat. A run of two or more successful calls of the
 * same tool becomes one group row; a call that runs or failed stays alone so
 * that it shows. An AskUserQuestion call with a permission request shows only
 * as the question card.
 */
export function chatRows(items: ChatItem[]): ChatRow[] {
  const asked = new Set<string>();
  for (const it of items) {
    if (it.kind === "perm" && it.name === "AskUserQuestion" && it.toolUse) {
      asked.add(it.toolUse);
    }
  }
  const rows: ChatRow[] = [];
  const groupable = (it: ChatItem | undefined): it is ToolItem =>
    it?.kind === "tool" && it.result !== null && !it.error && !ungrouped.has(it.name);
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    if (it?.kind === "tool" && it.name === "AskUserQuestion" && asked.has(it.id)) {
      continue;
    }
    if (groupable(it)) {
      const ats = [i];
      while (groupable(items[i + 1]) && (items[i + 1] as ToolItem).name === it.name) {
        i++;
        ats.push(i);
      }
      rows.push(
        ats.length > 1
          ? { kind: "group", at: ats[0] ?? i, name: it.name, ats }
          : { kind: "item", at: i },
      );
      continue;
    }
    rows.push({ kind: "item", at: i });
  }
  return rows;
}

/** Returns the tool call of an AskUserQuestion request, or null. */
export function toolOf(items: ChatItem[], toolUse: string): ToolItem | null {
  if (!toolUse) {
    return null;
  }
  return items.find((i): i is ToolItem => i.kind === "tool" && i.id === toolUse) ?? null;
}

/** Returns a label of a question option without the (Recommended) mark, and whether it had it. */
export function recommended(label: string): { text: string; rec: boolean } {
  const m = /^(.*?)\s*\(recommended\)\s*$/i.exec(label);
  return m ? { text: m[1] || label, rec: true } : { text: label, rec: false };
}

/** A short time, as 840 ms or 2.4 s. */
export function msText(ms: number): string {
  return ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`;
}

/** The skills that Claude loaded after the last message of the user: the skills of this turn. */
export function turnSkills(items: ChatItem[]): string[] {
  let start = 0;
  for (let i = items.length - 1; i >= 0; i--) {
    if (items[i]?.kind === "user") {
      start = i + 1;
      break;
    }
  }
  return loadedSkills(items.slice(start));
}

/** Returns the skills that the chat loaded with the Skill tool, in the order of the first load. */
export function loadedSkills(items: ChatItem[]): string[] {
  const out: string[] = [];
  for (const it of items) {
    if (
      it.kind !== "tool" ||
      it.name !== "Skill" ||
      typeof it.input !== "object" ||
      it.input === null
    ) {
      continue;
    }
    const name = (it.input as Record<string, unknown>).skill;
    if (typeof name === "string" && name !== "" && !out.includes(name)) {
      out.push(name);
    }
  }
  return out;
}
