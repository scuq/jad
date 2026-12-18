// A minimal client of the Language Server Protocol (LSP) for Monaco. Each
// repo and language has one server in the container, reached through
// /ws/lsp. The server is untrusted: its text goes into Monaco as data, and
// hover text renders as Markdown without HTML or command links.
import type * as Monaco from "monaco-editor/editor/editor.api.js";

type M = typeof Monaco;
type Model = Monaco.editor.ITextModel;

/** The server of each Monaco language, and the languageId of LSP. */
export const serverOf: Record<string, string> = {
  go: "go",
  typescript: "typescript",
  javascript: "typescript",
  python: "python",
  rust: "rust",
  c: "c",
  cpp: "c",
};

/** The root of the repo in the container. */
const root = "file:///work";

/** Returns the LSP URI of a path of the repo. */
export function fileURI(path: string): string {
  return `${root}/${path.split("/").map(encodeURIComponent).join("/")}`;
}

/** Returns the path of the repo of an LSP URI, or null if it is outside the repo. */
export function pathOf(uri: string): string | null {
  if (!uri.startsWith(`${root}/`)) {
    return null;
  }
  const p = uri
    .slice(root.length + 1)
    .split("/")
    .map(decodeURIComponent);
  return p.includes("..") ? null : p.join("/");
}

/** Maps the severity of LSP to the severity of Monaco. */
export function severity(m: M, s: number | undefined): Monaco.MarkerSeverity {
  switch (s) {
    case 1:
      return m.MarkerSeverity.Error;
    case 2:
      return m.MarkerSeverity.Warning;
    case 3:
      return m.MarkerSeverity.Info;
  }
  return m.MarkerSeverity.Hint;
}

interface LspRange {
  start: { line: number; character: number };
  end: { line: number; character: number };
}

function range(r: LspRange): Monaco.IRange {
  return {
    startLineNumber: r.start.line + 1,
    startColumn: r.start.character + 1,
    endLineNumber: r.end.line + 1,
    endColumn: r.end.character + 1,
  };
}

/** Returns the Markdown of LSP hover contents. */
export function hoverText(c: unknown): string[] {
  const one = (x: unknown): string => {
    if (typeof x === "string") {
      return x;
    }
    const o = x as { kind?: string; language?: string; value?: string };
    if (o.language !== undefined) {
      return `\`\`\`${o.language}\n${o.value ?? ""}\n\`\`\``;
    }
    return o.value ?? "";
  };
  const list = Array.isArray(c) ? c.map(one) : [one(c)];
  return list.filter((s) => s.trim() !== "");
}

const timeout = 10_000;

/** One server of one repo and language. */
class Client {
  private ws: WebSocket;
  private next = 1;
  private pending = new Map<number, { ok: (v: unknown) => void; fail: (e: Error) => void }>();
  private versions = new Map<string, number>();
  private ready: Promise<void>;
  closed = false;

  constructor(
    private m: M,
    readonly repo: string,
    readonly server: string,
    private onEnd: (reason: string) => void,
  ) {
    const url = `wss://${location.host}/ws/lsp?repo=${encodeURIComponent(repo)}&lang=${encodeURIComponent(server)}`;
    this.ws = new WebSocket(url);
    this.ws.onmessage = (e) => this.receive(String(e.data));
    this.ws.onclose = (e) => this.end(e.reason || "the connection closed");
    this.ready = new Promise<void>((ok, fail) => {
      this.ws.onopen = () => ok();
      this.ws.onerror = () => fail(new Error("no connection"));
    }).then(async () => {
      await this.request("initialize", {
        processId: null,
        clientInfo: { name: "aditor" },
        rootUri: root,
        workspaceFolders: [{ uri: root, name: "work" }],
        capabilities: {
          textDocument: {
            synchronization: { didSave: true },
            hover: { contentFormat: ["markdown", "plaintext"] },
            completion: {
              completionItem: {
                snippetSupport: true,
                documentationFormat: ["markdown", "plaintext"],
              },
            },
            definition: {},
            publishDiagnostics: {},
          },
          workspace: { workspaceFolders: true, configuration: true },
        },
      });
      this.notify("initialized", {});
    });
  }

  private end(reason: string): void {
    if (this.closed) {
      return;
    }
    this.closed = true;
    for (const p of this.pending.values()) {
      p.fail(new Error(reason));
    }
    this.pending.clear();
    for (const model of this.m.editor.getModels()) {
      if (model.uri.authority === this.repo) {
        this.m.editor.setModelMarkers(model, `lsp-${this.server}`, []);
      }
    }
    this.onEnd(reason);
  }

  close(): void {
    this.ws.close();
    this.end("closed");
  }

  private send(msg: object): void {
    if (this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ jsonrpc: "2.0", ...msg }));
    }
  }

  private notify(method: string, params: unknown): void {
    this.send({ method, params });
  }

  async request(method: string, params: unknown): Promise<unknown> {
    const id = this.next++;
    return new Promise((ok, fail) => {
      const t = setTimeout(() => {
        this.pending.delete(id);
        fail(new Error(`${method}: no answer`));
      }, timeout);
      this.pending.set(id, {
        ok: (v) => {
          clearTimeout(t);
          ok(v);
        },
        fail: (e) => {
          clearTimeout(t);
          fail(e);
        },
      });
      this.send({ id, method, params });
    });
  }

  /** A request after initialize. */
  async call(method: string, params: unknown): Promise<unknown> {
    await this.ready;
    return this.request(method, params);
  }

  private receive(text: string): void {
    let msg: {
      id?: number | string;
      method?: string;
      params?: unknown;
      result?: unknown;
      error?: { message: string };
    };
    try {
      msg = JSON.parse(text);
    } catch {
      return;
    }
    if (msg.method === undefined && typeof msg.id === "number") {
      const p = this.pending.get(msg.id);
      this.pending.delete(msg.id);
      if (msg.error) {
        p?.fail(new Error(msg.error.message));
      } else {
        p?.ok(msg.result);
      }
      return;
    }
    if (msg.method === "textDocument/publishDiagnostics") {
      this.diagnostics(
        msg.params as {
          uri: string;
          diagnostics: {
            range: LspRange;
            severity?: number;
            message: string;
            source?: string;
            code?: unknown;
          }[];
        },
      );
      return;
    }
    if (msg.id !== undefined && msg.method !== undefined) {
      this.answer(msg.id, msg.method, msg.params);
    }
  }

  /** Answers the requests of a server. The client changes no file for it. */
  private answer(id: number | string, method: string, params: unknown): void {
    switch (method) {
      case "workspace/configuration": {
        const items = (params as { items?: unknown[] }).items ?? [];
        this.send({ id, result: items.map(() => null) });
        return;
      }
      case "workspace/workspaceFolders":
        this.send({ id, result: [{ uri: root, name: "work" }] });
        return;
      case "window/workDoneProgress/create":
      case "client/registerCapability":
      case "client/unregisterCapability":
        this.send({ id, result: null });
        return;
      case "workspace/applyEdit":
        this.send({
          id,
          result: { applied: false, failureReason: "aditor changes files only through the editor" },
        });
        return;
    }
    this.send({ id, error: { code: -32601, message: `${method} is not supported` } });
  }

  private diagnostics(p: {
    uri: string;
    diagnostics: {
      range: LspRange;
      severity?: number;
      message: string;
      source?: string;
      code?: unknown;
    }[];
  }): void {
    const path = pathOf(p.uri);
    if (path === null) {
      return;
    }
    const model = this.m.editor.getModel(
      this.m.Uri.from({ scheme: "aditor", authority: this.repo, path: `/${path}` }),
    );
    if (!model) {
      return;
    }
    this.m.editor.setModelMarkers(
      model,
      `lsp-${this.server}`,
      p.diagnostics.map((d) => ({
        ...range(d.range),
        severity: severity(this.m, d.severity),
        message: String(d.message),
        source: d.source ? String(d.source) : undefined,
        code: typeof d.code === "string" || typeof d.code === "number" ? String(d.code) : undefined,
      })),
    );
  }

  open(model: Model, path: string): void {
    const uri = fileURI(path);
    this.versions.set(uri, model.getVersionId());
    void this.ready.then(() =>
      this.notify("textDocument/didOpen", {
        textDocument: {
          uri,
          languageId: model.getLanguageId(),
          version: model.getVersionId(),
          text: model.getValue(),
        },
      }),
    );
  }

  change(model: Model, path: string): void {
    const uri = fileURI(path);
    void this.ready.then(() =>
      this.notify("textDocument/didChange", {
        textDocument: { uri, version: model.getVersionId() },
        contentChanges: [{ text: model.getValue() }],
      }),
    );
  }

  saved(path: string): void {
    void this.ready.then(() =>
      this.notify("textDocument/didSave", { textDocument: { uri: fileURI(path) } }),
    );
  }

  closeDoc(path: string): void {
    void this.ready.then(() =>
      this.notify("textDocument/didClose", { textDocument: { uri: fileURI(path) } }),
    );
  }

  // The providers below turn the answers of the server into Monaco types.

  async hover(path: string, pos: Monaco.Position): Promise<Monaco.languages.Hover | null> {
    const r = (await this.call("textDocument/hover", {
      textDocument: { uri: fileURI(path) },
      position: { line: pos.lineNumber - 1, character: pos.column - 1 },
    })) as { contents: unknown; range?: LspRange } | null;
    if (!r) {
      return null;
    }
    const contents = hoverText(r.contents).map((value) => ({
      value,
      isTrusted: false,
      supportHtml: false,
    }));
    return contents.length ? { contents, range: r.range ? range(r.range) : undefined } : null;
  }

  async complete(
    model: Model,
    path: string,
    pos: Monaco.Position,
  ): Promise<Monaco.languages.CompletionList> {
    const r = (await this.call("textDocument/completion", {
      textDocument: { uri: fileURI(path) },
      position: { line: pos.lineNumber - 1, character: pos.column - 1 },
    })) as { items?: unknown[]; isIncomplete?: boolean } | unknown[] | null;
    const items = (Array.isArray(r) ? r : (r?.items ?? [])) as {
      label: string;
      kind?: number;
      detail?: string;
      documentation?: string | { value: string };
      insertText?: string;
      insertTextFormat?: number;
      textEdit?: { newText: string; range?: LspRange; replace?: LspRange };
      sortText?: string;
      filterText?: string;
    }[];
    const word = model.getWordUntilPosition(pos);
    const fallback = {
      startLineNumber: pos.lineNumber,
      endLineNumber: pos.lineNumber,
      startColumn: word.startColumn,
      endColumn: word.endColumn,
    };
    const k = this.m.languages.CompletionItemKind;
    // LSP CompletionItemKind 1 to 25, in its order.
    const kinds = [
      k.Text,
      k.Text,
      k.Method,
      k.Function,
      k.Constructor,
      k.Field,
      k.Variable,
      k.Class,
      k.Interface,
      k.Module,
      k.Property,
      k.Unit,
      k.Value,
      k.Enum,
      k.Keyword,
      k.Snippet,
      k.Color,
      k.File,
      k.Reference,
      k.Folder,
      k.EnumMember,
      k.Constant,
      k.Struct,
      k.Event,
      k.Operator,
      k.TypeParameter,
    ];
    return {
      incomplete: !Array.isArray(r) && !!r?.isIncomplete,
      suggestions: items.slice(0, 2000).map((it) => {
        const edit = it.textEdit;
        const er = edit?.range ?? edit?.replace;
        const doc = it.documentation;
        return {
          label: String(it.label),
          kind: kinds[it.kind ?? 1] ?? k.Text,
          detail: it.detail ? String(it.detail) : undefined,
          documentation:
            typeof doc === "string"
              ? doc
              : doc
                ? { value: String(doc.value), isTrusted: false }
                : undefined,
          insertText: edit?.newText ?? it.insertText ?? String(it.label),
          insertTextRules:
            it.insertTextFormat === 2
              ? this.m.languages.CompletionItemInsertTextRule.InsertAsSnippet
              : undefined,
          range: er ? range(er) : fallback,
          sortText: it.sortText,
          filterText: it.filterText,
        };
      }),
    };
  }

  async definition(path: string, pos: Monaco.Position): Promise<Monaco.languages.Location[]> {
    const r = (await this.call("textDocument/definition", {
      textDocument: { uri: fileURI(path) },
      position: { line: pos.lineNumber - 1, character: pos.column - 1 },
    })) as unknown;
    const list = (Array.isArray(r) ? r : r ? [r] : []) as {
      uri?: string;
      range?: LspRange;
      targetUri?: string;
      targetSelectionRange?: LspRange;
    }[];
    const out: Monaco.languages.Location[] = [];
    for (const l of list) {
      const p = pathOf(l.uri ?? l.targetUri ?? "");
      const rg = l.range ?? l.targetSelectionRange;
      if (p !== null && rg) {
        out.push({
          uri: this.m.Uri.from({ scheme: "aditor", authority: this.repo, path: `/${p}` }),
          range: range(rg),
        });
      }
    }
    return out;
  }
}

const clients = new Map<string, Client | { failed: string; at: number }>();
const registered = new Set<string>();
const statusHandlers = new Map<string, (text: string) => void>();
const openers = new Map<string, (path: string, line: number, col: number) => void>();
let changeTimers = new Map<string, ReturnType<typeof setTimeout>>();
let openerSet = false;

/**
 * Sets the functions of the editor of a repo: status shows a state of a
 * server, and open opens a file at a position, for "go to definition" into
 * another file.
 */
export function bind(
  m: M,
  repo: string,
  status: (text: string) => void,
  open: (path: string, line: number, col: number) => void,
): () => void {
  statusHandlers.set(repo, status);
  openers.set(repo, open);
  if (!openerSet) {
    openerSet = true;
    m.editor.registerEditorOpener({
      openCodeEditor(_source, resource, sel) {
        const f = openers.get(resource.authority);
        if (resource.scheme !== "aditor" || !f) {
          return false;
        }
        const pos =
          sel && "startLineNumber" in sel
            ? { lineNumber: sel.startLineNumber, column: sel.startColumn }
            : sel;
        f(resource.path.slice(1), pos?.lineNumber ?? 1, pos?.column ?? 1);
        return true;
      },
    });
  }
  return () => {
    statusHandlers.delete(repo);
    openers.delete(repo);
  };
}

function pathOfModel(model: Model): string {
  return model.uri.path.slice(1);
}

function clientFor(m: M, model: Model, create: boolean): Client | null {
  const server = serverOf[model.getLanguageId()];
  if (!server || model.uri.scheme !== "aditor") {
    return null;
  }
  const key = `${model.uri.authority}/${server}`;
  const c = clients.get(key);
  if (c instanceof Client && !c.closed) {
    return c;
  }
  // After a failure, wait a minute before the next try.
  if (!create || (c && !(c instanceof Client) && Date.now() - c.at < 60_000)) {
    return null;
  }
  const repo = model.uri.authority;
  const n = new Client(m, repo, server, (reason) => {
    clients.set(key, { failed: reason, at: Date.now() });
    if (reason !== "closed") {
      statusHandlers.get(repo)?.(`Language server for ${server}: ${reason}`);
    }
  });
  clients.set(key, n);
  register(m, model.getLanguageId());
  // Open the other models of the repo and the server on the new server.
  for (const other of m.editor.getModels()) {
    if (
      other !== model &&
      other.uri.authority === repo &&
      serverOf[other.getLanguageId()] === server &&
      other.uri.scheme === "aditor"
    ) {
      n.open(other, pathOfModel(other));
    }
  }
  return n;
}

/**
 * Sends a change of the model that waits for its timer now, so a request
 * after it sees the text of the editor. It returns the client.
 */
function flush(m: M, model: Model): Client | null {
  const c = clientFor(m, model, false);
  const key = model.uri.toString();
  if (changeTimers.has(key)) {
    clearTimeout(changeTimers.get(key));
    changeTimers.delete(key);
    c?.change(model, pathOfModel(model));
  }
  return c;
}

function register(m: M, lang: string): void {
  if (registered.has(lang)) {
    return;
  }
  registered.add(lang);
  m.languages.registerHoverProvider(lang, {
    provideHover: async (model, pos) =>
      (await flush(m, model)
        ?.hover(pathOfModel(model), pos)
        .catch(() => null)) ?? null,
  });
  m.languages.registerCompletionItemProvider(lang, {
    triggerCharacters: [".", ":", ">", "/", '"', "'"],
    provideCompletionItems: async (model, pos) =>
      (await flush(m, model)
        ?.complete(model, pathOfModel(model), pos)
        .catch(() => null)) ?? { suggestions: [] },
  });
  m.languages.registerDefinitionProvider(lang, {
    provideDefinition: async (model, pos) =>
      (await flush(m, model)
        ?.definition(pathOfModel(model), pos)
        .catch(() => [])) ?? [],
  });
}

/** Tells the server of a new model about it, and follows its changes. */
export function attach(m: M, model: Model): void {
  const c = clientFor(m, model, true);
  if (!c) {
    return;
  }
  const path = pathOfModel(model);
  c.open(model, path);
  model.onDidChangeContent(() => {
    const key = model.uri.toString();
    clearTimeout(changeTimers.get(key));
    changeTimers.set(
      key,
      setTimeout(() => flush(m, model), 300),
    );
  });
  model.onWillDispose(() => {
    clearTimeout(changeTimers.get(model.uri.toString()));
    clientFor(m, model, false)?.closeDoc(path);
  });
}

/** Tells the server that the file of a model is saved. */
export function saved(m: M, model: Model): void {
  clientFor(m, model, false)?.saved(pathOfModel(model));
}

/** Ends the servers of a repo. */
export function closeRepo(repo: string): void {
  for (const [key, c] of clients) {
    if (key.startsWith(`${repo}/`)) {
      if (c instanceof Client) {
        c.close();
      }
      clients.delete(key);
    }
  }
  changeTimers = new Map([...changeTimers].filter(([k]) => !k.includes(`//${repo}/`)));
}
