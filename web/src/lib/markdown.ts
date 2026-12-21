/**
 * A small Markdown parser for the chat. It turns the text of Claude into a
 * tree of blocks and inlines that the view renders with Svelte elements, never
 * with {@html}: raw HTML in the text stays text, so the untrusted output of
 * Claude (ADR-010) cannot run a script. A link opens only an https URL; an
 * image shows as its alt text and loads nothing.
 */

/** A file of the workspace, relative to the repo, with an optional position. */
export interface FileRef {
  path: string;
  line?: number;
  col?: number;
}

export type Inline =
  | { t: "text"; v: string }
  | { t: "code"; v: string; file?: FileRef }
  | { t: "strong" | "em" | "del"; c: Inline[] }
  | { t: "link"; href: string; c: Inline[] }
  | { t: "file"; ref: FileRef; c: Inline[] }
  | { t: "br" };

export type Align = "left" | "center" | "right" | "";

export type Block =
  | { t: "p"; c: Inline[] }
  | { t: "h"; level: number; c: Inline[] }
  | { t: "code"; lang: string; v: string }
  | { t: "list"; ordered: boolean; start: number; items: Block[][] }
  | { t: "quote"; c: Block[] }
  | { t: "table"; align: Align[]; head: Inline[][]; rows: Inline[][][] }
  | { t: "hr" };

const fenceRe = /^ {0,3}(`{3,}|~{3,})\s*([^\s`]*)[^`]*$/;
const headRe = /^ {0,3}(#{1,6})(?:\s+(.*?))?\s*#*\s*$/;
const hrRe = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/;
const quoteRe = /^ {0,3}> ?(.*)$/;
const itemRe = /^(\s*)([-*+]|\d{1,9}[.)])(\s+|$)(.*)$/;
const delimRe = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

/** The deepest nesting of lists and quotes that the parser follows. */
const depthMax = 12;

/** Parses Markdown into blocks. cwd is the working directory of the chat:
 * an absolute path under it becomes a file of the workspace. */
export function parseMarkdown(text: string, cwd = ""): Block[] {
  return blocks(text.replace(/\r\n?/g, "\n").split("\n"), cwd, 0);
}

function isTableStart(lines: string[], i: number): boolean {
  const a = lines[i] ?? "";
  const b = lines[i + 1] ?? "";
  return a.includes("|") && b.includes("-") && delimRe.test(b);
}

/** True when a line starts a block that ends a paragraph. */
function startsBlock(lines: string[], i: number): boolean {
  const l = lines[i] ?? "";
  return (
    fenceRe.test(l) ||
    headRe.test(l) ||
    hrRe.test(l) ||
    quoteRe.test(l) ||
    itemRe.test(l) ||
    isTableStart(lines, i)
  );
}

function indentOf(l: string): number {
  return (/^\s*/.exec(l)?.[0] ?? "").replace(/\t/g, "    ").length;
}

/** Removes up to n columns of indent. */
function dedent(l: string, n: number): string {
  let i = 0;
  let col = 0;
  while (i < l.length && col < n && (l[i] === " " || l[i] === "\t")) {
    col += l[i] === "\t" ? 4 : 1;
    i++;
  }
  return l.slice(i);
}

function blocks(lines: string[], cwd: string, depth: number): Block[] {
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const l = lines[i] ?? "";
    if (l.trim() === "") {
      i++;
      continue;
    }
    const fence = fenceRe.exec(l);
    if (fence) {
      const mark = fence[1] ?? "```";
      const ind = indentOf(l);
      const body: string[] = [];
      i++;
      while (i < lines.length) {
        const c = lines[i] ?? "";
        const t = c.trim();
        if (t[0] === mark[0] && t.length >= mark.length && /^(`+|~+)$/.test(t)) {
          i++;
          break;
        }
        body.push(dedent(c, ind));
        i++;
      }
      out.push({ t: "code", lang: (fence[2] ?? "").toLowerCase(), v: body.join("\n") });
      continue;
    }
    const head = headRe.exec(l);
    if (head) {
      out.push({ t: "h", level: head[1]?.length ?? 1, c: inlines(head[2] ?? "", cwd) });
      i++;
      continue;
    }
    if (hrRe.test(l)) {
      out.push({ t: "hr" });
      i++;
      continue;
    }
    if (quoteRe.test(l)) {
      const body: string[] = [];
      while (i < lines.length && (lines[i] ?? "").trim() !== "") {
        const q = quoteRe.exec(lines[i] ?? "");
        body.push(q ? (q[1] ?? "") : (lines[i] ?? ""));
        i++;
      }
      out.push({
        t: "quote",
        c:
          depth < depthMax
            ? blocks(body, cwd, depth + 1)
            : [{ t: "p", c: [{ t: "text", v: body.join("\n") }] }],
      });
      continue;
    }
    if (isTableStart(lines, i)) {
      const head = cells(l);
      const align = cells(lines[i + 1] ?? "").map((c): Align => {
        const left = c.startsWith(":");
        const right = c.endsWith(":");
        return left && right ? "center" : right ? "right" : left ? "left" : "";
      });
      i += 2;
      const rows: Inline[][][] = [];
      while (i < lines.length && (lines[i] ?? "").includes("|") && (lines[i] ?? "").trim() !== "") {
        rows.push(cells(lines[i] ?? "").map((c) => inlines(c, cwd)));
        i++;
      }
      out.push({ t: "table", align, head: head.map((c) => inlines(c, cwd)), rows });
      continue;
    }
    const item = itemRe.exec(l);
    if (item) {
      const [list, next] = parseList(lines, i, cwd, depth);
      out.push(list);
      i = next;
      continue;
    }
    const para: string[] = [l.trim()];
    i++;
    while (i < lines.length && (lines[i] ?? "").trim() !== "" && !startsBlock(lines, i)) {
      para.push((lines[i] ?? "").trim());
      i++;
    }
    out.push({ t: "p", c: inlines(para.join("\n"), cwd) });
  }
  return out;
}

/** Parses one list from line i on. Returns the list and the next line. */
function parseList(lines: string[], start: number, cwd: string, depth: number): [Block, number] {
  const first = itemRe.exec(lines[start] ?? "");
  const base = indentOf(lines[start] ?? "");
  const ordered = /\d/.test(first?.[2] ?? "");
  const items: Block[][] = [];
  let i = start;
  while (i < lines.length) {
    const m = itemRe.exec(lines[i] ?? "");
    if (!m || indentOf(lines[i] ?? "") !== base || /\d/.test(m[2] ?? "") !== ordered) {
      break;
    }
    // The content of an item starts after its marker.
    const content = base + (m[2]?.length ?? 1) + Math.max(1, Math.min(4, m[3]?.length ?? 1));
    const body: string[] = [m[4] ?? ""];
    i++;
    while (i < lines.length) {
      const l = lines[i] ?? "";
      if (l.trim() === "") {
        // A blank line ends the item unless indented content follows.
        const n = lines[i + 1] ?? "";
        if (n.trim() !== "" && indentOf(n) >= content) {
          body.push("");
          i++;
          continue;
        }
        break;
      }
      if (indentOf(l) >= content) {
        body.push(dedent(l, content));
      } else if (itemRe.test(l) && indentOf(l) > base) {
        // A nested list with less indent than the content.
        body.push(dedent(l, base + 2));
      } else if (!startsBlock(lines, i) && indentOf(l) > base) {
        body.push(l.trim());
      } else if (!startsBlock(lines, i) && body.length > 0 && (lines[i - 1] ?? "").trim() !== "") {
        // A lazy continuation of the paragraph of the item.
        body.push(l.trim());
      } else {
        break;
      }
      i++;
    }
    items.push(
      depth < depthMax
        ? blocks(body, cwd, depth + 1)
        : [{ t: "p", c: [{ t: "text", v: body.join("\n") }] }],
    );
    // A blank line between items keeps the list.
    if (
      (lines[i] ?? "").trim() === "" &&
      itemRe.test(lines[i + 1] ?? "") &&
      indentOf(lines[i + 1] ?? "") === base
    ) {
      i++;
    }
  }
  const startNum = ordered ? Number.parseInt(first?.[2] ?? "1", 10) || 1 : 1;
  return [{ t: "list", ordered, start: startNum, items }, i];
}

/** Splits a table row into its cells. A \| stays in the cell. */
function cells(row: string): string[] {
  let r = row.trim();
  if (r.startsWith("|")) {
    r = r.slice(1);
  }
  if (r.endsWith("|") && !r.endsWith("\\|")) {
    r = r.slice(0, -1);
  }
  const out: string[] = [];
  let cur = "";
  let code = false;
  for (let i = 0; i < r.length; i++) {
    const ch = r[i];
    if (ch === "\\" && r[i + 1] === "|") {
      cur += "|";
      i++;
    } else if (ch === "`") {
      code = !code;
      cur += ch;
    } else if (ch === "|" && !code) {
      out.push(cur.trim());
      cur = "";
    } else {
      cur += ch;
    }
  }
  out.push(cur.trim());
  return out;
}

// Inlines.

const escapable = "\\`*_{}[]()#+-.!|~<>\"'";

/** Returns the URL if it is an https URL, or "". */
export function safeHref(u: string): string {
  try {
    const url = new URL(u.trim());
    return url.protocol === "https:" ? url.href : "";
  } catch {
    return "";
  }
}

/** File names without an extension that the chat links. */
const bareNames = new Set([
  "Makefile",
  "Dockerfile",
  "Containerfile",
  "Justfile",
  "LICENSE",
  "README",
  "go.mod",
  "go.sum",
]);
/** Extensions that a path without a slash needs to be a link. */
const knownExt =
  /\.(ts|tsx|js|jsx|mjs|cjs|svelte|vue|go|py|rs|java|kt|c|h|cc|cpp|hpp|cs|rb|php|swift|sh|bash|zsh|ps1|md|txt|json|jsonc|yaml|yml|toml|ini|cfg|conf|xml|html|css|scss|sql|lock|mod|sum|env|gradle|proto|tf|lua|dart|ex|exs|nix)$/;
const pathRe = /^(\/?(?:[\w.@+-]+\/)*[\w.@+-]+)(?::(\d+)(?::(\d+))?)?$/;

/**
 * Returns the file that a text names, as `src/a.ts:12`, or null. A path
 * without a slash needs a known extension. An absolute path must be under
 * cwd. A path with .. is never a file of the workspace.
 */
export function fileRef(s: string, cwd: string): FileRef | null {
  const m = pathRe.exec(s.trim());
  if (!m) {
    return null;
  }
  let p = m[1] ?? "";
  if (p.startsWith("/")) {
    const root = cwd.replace(/\/+$/, "");
    if (!root || !p.startsWith(`${root}/`)) {
      return null;
    }
    p = p.slice(root.length + 1);
  }
  p = p.replace(/^(\.\/)+/, "");
  const segs = p.split("/");
  if (p === "" || segs.some((x) => x === "" || x === "." || x === "..")) {
    return null;
  }
  const name = segs[segs.length - 1] ?? "";
  const hasExt = /\.[A-Za-z][A-Za-z0-9]{0,7}$/.test(name);
  if (!(bareNames.has(name) || (segs.length > 1 ? hasExt : knownExt.test(name)))) {
    return null;
  }
  const ref: FileRef = { path: p };
  if (m[2]) {
    ref.line = Number(m[2]);
    if (m[3]) {
      ref.col = Number(m[3]);
    }
  }
  return ref;
}

/** Parses the inline Markdown of a block. */
export function inlines(s: string, cwd = "", depth = 0): Inline[] {
  const out: Inline[] = [];
  let buf = "";
  const flush = (): void => {
    if (buf) {
      out.push(...plain(buf, cwd));
      buf = "";
    }
  };
  let i = 0;
  while (i < s.length) {
    const ch = s[i] ?? "";
    if (ch === "\\" && i + 1 < s.length) {
      const n = s[i + 1] ?? "";
      if (n === "\n") {
        flush();
        out.push({ t: "br" });
        i += 2;
        continue;
      }
      if (escapable.includes(n)) {
        buf += n;
        i += 2;
        continue;
      }
    }
    if (ch === "`") {
      const run = /^`+/.exec(s.slice(i))?.[0] ?? "`";
      const end = s.indexOf(run, i + run.length);
      if (end > 0) {
        let v = s.slice(i + run.length, end).replace(/\n/g, " ");
        if (/^ .* $/.test(v) && v.trim() !== "") {
          v = v.slice(1, -1);
        }
        flush();
        const f = fileRef(v, cwd);
        out.push(f ? { t: "code", v, file: f } : { t: "code", v });
        i = end + run.length;
        continue;
      }
      buf += run;
      i += run.length;
      continue;
    }
    if (depth < depthMax && (ch === "*" || ch === "_" || ch === "~")) {
      const em = emphasis(s, i, cwd, depth);
      if (em) {
        flush();
        out.push(em.node);
        i = em.end;
        continue;
      }
    }
    if (ch === "!" && s[i + 1] === "[") {
      const l = link(s, i + 1);
      if (l) {
        flush();
        out.push({ t: "text", v: l.text ? `[image: ${l.text}]` : "[image]" });
        i = l.end;
        continue;
      }
    }
    if (ch === "[" && depth < depthMax) {
      const l = link(s, i);
      if (l) {
        flush();
        const c = inlines(l.text, cwd, depth + 1);
        const href = safeHref(l.href);
        const f = href
          ? null
          : fileRef(l.href.replace(/#L(\d+)(?:C(\d+))?$/, ":$1:$2").replace(/:$/, ""), cwd);
        if (href) {
          out.push({ t: "link", href, c });
        } else if (f) {
          out.push({ t: "file", ref: f, c });
        } else {
          out.push(...c);
        }
        i = l.end;
        continue;
      }
    }
    if (ch === "<") {
      const a = /^<(https:\/\/[^\s<>]+)>/.exec(s.slice(i));
      if (a) {
        flush();
        out.push({ t: "link", href: safeHref(a[1] ?? ""), c: [{ t: "text", v: a[1] ?? "" }] });
        i += a[0].length;
        continue;
      }
    }
    if (ch === "\n" && buf.endsWith("  ")) {
      buf = buf.replace(/ +$/, "");
      flush();
      out.push({ t: "br" });
      i++;
      continue;
    }
    buf += ch;
    i++;
  }
  flush();
  return out;
}

/** Parses [text](href) at i. */
function link(s: string, i: number): { text: string; href: string; end: number } | null {
  let level = 0;
  let j = i;
  for (; j < s.length; j++) {
    const ch = s[j];
    if (ch === "\\") {
      j++;
    } else if (ch === "[") {
      level++;
    } else if (ch === "]") {
      level--;
      if (level === 0) {
        break;
      }
    }
  }
  if (level !== 0 || s[j + 1] !== "(") {
    return null;
  }
  const m = /^\(\s*<?([^\s()<>]*(?:\([^\s()]*\)[^\s()<>]*)*)>?(?:\s+"[^"]*")?\s*\)/.exec(
    s.slice(j + 1),
  );
  if (!m) {
    return null;
  }
  return { text: s.slice(i + 1, j), href: m[1] ?? "", end: j + 1 + m[0].length };
}

const wordRe = /[\p{L}\p{N}]/u;

/** Parses **strong**, *em*, _em_, __strong__ or ~~del~~ at i. */
function emphasis(
  s: string,
  i: number,
  cwd: string,
  depth: number,
): { node: Inline; end: number } | null {
  const ch = s[i] ?? "";
  const double = s[i + 1] === ch;
  if (ch === "~" && !double) {
    return null;
  }
  const mark = double ? ch + ch : ch;
  const after = s[i + mark.length] ?? "";
  if (after === "" || /\s/.test(after) || after === ch) {
    return null;
  }
  if (ch === "_" && i > 0 && wordRe.test(s[i - 1] ?? "")) {
    return null;
  }
  let from = i + mark.length;
  for (;;) {
    const end = s.indexOf(mark, from);
    if (end < 0) {
      return null;
    }
    const before = s[end - 1] ?? "";
    const next = s[end + mark.length] ?? "";
    const okEnd =
      end > i + mark.length &&
      !/\s/.test(before) &&
      before !== "\\" &&
      !(mark.length === 1 && next === ch) &&
      !(ch === "_" && wordRe.test(next));
    // A code span between the marks hides a mark in it.
    const ticks = (s.slice(i + mark.length, end).match(/`/g) ?? []).length;
    if (okEnd && ticks % 2 === 0) {
      const inner = inlines(s.slice(i + mark.length, end), cwd, depth + 1);
      const t = ch === "~" ? "del" : double ? "strong" : "em";
      return { node: { t, c: inner }, end: end + mark.length };
    }
    from = end + 1;
  }
}

const urlRe = /https:\/\/[^\s<>"'`]+/g;
const proseFileRe =
  /(?<![\w/.@+-])(\/?(?:[\w.@+-]+\/)+[\w.@+-]+\.[A-Za-z][A-Za-z0-9]{0,7})(?::(\d+)(?::(\d+))?)?(?![\w/])/g;

/** Turns plain text into text, bare https links and workspace paths. */
function plain(s: string, cwd: string): Inline[] {
  const out: Inline[] = [];
  let at = 0;
  const text = (v: string): void => {
    if (v) {
      out.push(...paths(v, cwd));
    }
  };
  for (const m of s.matchAll(urlRe)) {
    // Trailing punctuation ends a sentence, not the URL.
    const u = m[0].replace(/[.,;:!?)\]]+$/, "");
    const idx = m.index ?? 0;
    text(s.slice(at, idx));
    const href = safeHref(u);
    out.push(href ? { t: "link", href, c: [{ t: "text", v: u }] } : { t: "text", v: u });
    at = idx + u.length;
  }
  text(s.slice(at));
  return out;
}

function paths(s: string, cwd: string): Inline[] {
  const out: Inline[] = [];
  let at = 0;
  for (const m of s.matchAll(proseFileRe)) {
    const f = fileRef(m[0], cwd);
    if (!f) {
      continue;
    }
    const idx = m.index ?? 0;
    if (idx > at) {
      out.push({ t: "text", v: s.slice(at, idx) });
    }
    out.push({ t: "file", ref: f, c: [{ t: "text", v: m[0] }] });
    at = idx + m[0].length;
  }
  if (at < s.length) {
    out.push({ t: "text", v: s.slice(at) });
  }
  return out;
}

// Syntax highlighting.

/** A piece of highlighted code: c is the class of the token, "" for plain text. */
export interface Token {
  c: "" | "kw" | "str" | "num" | "com" | "add" | "del" | "meta";
  v: string;
}

const keywords = new Set(
  (
    "abstract as async await break case catch chan class const continue def default defer del do elif else enum " +
    "export extends false final finally fn for from func function go goto if impl import in instanceof interface " +
    "is lambda let loop match mod module mut new nil none null None not of or and package pass private protected " +
    "pub public raise range return select self static struct super switch this throw throws trait true True False " +
    "try type typeof undefined unsafe use var void where while with yield fi then esac done echo local readonly " +
    "SELECT FROM WHERE INSERT UPDATE DELETE INTO VALUES CREATE TABLE JOIN ON AND OR NOT NULL ORDER BY GROUP LIMIT"
  ).split(" "),
);

const hashComment = new Set([
  "py",
  "python",
  "sh",
  "bash",
  "zsh",
  "shell",
  "console",
  "yaml",
  "yml",
  "toml",
  "rb",
  "ruby",
  "make",
  "makefile",
  "dockerfile",
  "ini",
  "conf",
  "nix",
  "r",
  "perl",
  "ps1",
  "powershell",
]);
const dashComment = new Set(["sql", "lua", "haskell", "hs"]);

/** Code longer than this shows without colors: highlighting costs time per frame. */
export const highlightMax = 20_000;

/** Splits code into tokens for a light highlighting. */
export function highlight(code: string, lang: string): Token[] {
  const l = lang.toLowerCase();
  if (code.length > highlightMax || l === "text" || l === "txt" || l === "plain") {
    return [{ c: "", v: code }];
  }
  if (l === "diff" || l === "patch") {
    return code.split(/(?<=\n)/).map((line) => ({
      c: line.startsWith("+")
        ? "add"
        : line.startsWith("-")
          ? "del"
          : line.startsWith("@@")
            ? "meta"
            : "",
      v: line,
    }));
  }
  const com = hashComment.has(l) ? "#" : dashComment.has(l) ? "--" : "//";
  const parts = [
    com === "#"
      ? "#[^\\n]*"
      : com === "--"
        ? "--[^\\n]*"
        : "\\/\\/[^\\n]*|\\/\\*[\\s\\S]*?(?:\\*\\/|$)",
    '"(?:[^"\\\\\\n]|\\\\.)*"?',
    "'(?:[^'\\\\\\n]|\\\\.)*'?",
    "`(?:[^`\\\\]|\\\\.)*`?",
    "\\b\\d[\\d_]*(?:\\.\\d+)?(?:[eE][+-]?\\d+)?\\b|\\b0x[0-9a-fA-F]+\\b",
    "[A-Za-z_$][\\w$]*",
  ];
  const re = new RegExp(parts.map((p) => `(${p})`).join("|"), "g");
  const out: Token[] = [];
  let at = 0;
  const push = (c: Token["c"], v: string): void => {
    const last = out[out.length - 1];
    if (last && last.c === c) {
      last.v += v;
    } else {
      out.push({ c, v });
    }
  };
  for (const m of code.matchAll(re)) {
    const idx = m.index ?? 0;
    if (idx > at) {
      push("", code.slice(at, idx));
    }
    const v = m[0];
    if (m[1]) {
      push("com", v);
    } else if (m[2] || m[3] || m[4]) {
      push("str", v);
    } else if (m[5]) {
      push("num", v);
    } else {
      push(keywords.has(v) ? "kw" : "", v);
    }
    at = idx + v.length;
  }
  if (at < code.length) {
    push("", code.slice(at));
  }
  return out;
}

// Terminal sessions.

/** One line of a terminal session: a prompt and a command, or output. */
export interface SessionLine {
  prompt: string;
  text: string;
  output: boolean;
}

const sessionLangs = new Set(["console", "shell-session", "sh-session", "terminal"]);
const shellLangs = new Set(["sh", "bash", "zsh", "shell"]);

// A prompt: "$ ", "# ", "% ", or "user@host:~$ ". "> " is not a prompt: it
// starts the continuation of a quote, and Markdown quotes use it too.
const consolePrompt = /^((?:[\w.-]+@[\w.-]+(?::[^\s$#%]*)?\s?)?[$#%] )/;
// In a script, "# " starts a comment, so only "$ " is a prompt.
const shellPrompt = /^(\$ )/;

/**
 * Returns the lines of a code block as a terminal session, or null if the
 * block is no session. A console block is a session if one line has a
 * prompt; a shell block, if its first line starts with "$ ". A line after
 * a command that ends with a backslash continues that command.
 */
export function sessionLines(code: string, lang: string): SessionLine[] | null {
  const l = lang.toLowerCase();
  const lines = code.replace(/\n$/, "").split("\n");
  let re: RegExp;
  if (sessionLangs.has(l)) {
    re = consolePrompt;
  } else if (shellLangs.has(l) && shellPrompt.test(lines.find((x) => x.trim() !== "") ?? "")) {
    re = shellPrompt;
  } else {
    return null;
  }
  if (!lines.some((x) => re.test(x))) {
    return null;
  }
  const out: SessionLine[] = [];
  let open = false;
  for (const line of lines) {
    const m = open ? null : re.exec(line);
    if (open) {
      out.push({ prompt: "", text: line, output: false });
    } else if (m) {
      out.push({ prompt: m[1] ?? "", text: line.slice(m[1]?.length ?? 0), output: false });
    } else {
      out.push({ prompt: "", text: line, output: true });
    }
    open = !out[out.length - 1]!.output && /\\$/.test(line);
  }
  return out;
}

/** Returns the commands of a session, without prompts and output: the text to copy. */
export function sessionCommands(lines: SessionLine[]): string {
  return lines
    .filter((x) => !x.output)
    .map((x) => x.text)
    .join("\n");
}
