import { describe, expect, it } from "vitest";
import {
  fileRef,
  highlight,
  inlines,
  parseMarkdown,
  safeHref,
  sessionCommands,
  sessionLines,
} from "./markdown";

describe("parseMarkdown", () => {
  it("parses headings, paragraphs, lists, quotes, rules and code", () => {
    const b = parseMarkdown(
      "# Title\n\nSome **bold** text\nnext line\n\n- a\n- b\n  - c\n\n1. one\n2. two\n\n> quote\n\n---\n\n```go\nfmt.Println()\n```",
    );
    expect(b.map((x) => x.t)).toEqual(["h", "p", "list", "list", "quote", "hr", "code"]);
    expect(b[0]).toEqual({ t: "h", level: 1, c: [{ t: "text", v: "Title" }] });
    expect(b[1]).toEqual({
      t: "p",
      c: [
        { t: "text", v: "Some " },
        { t: "strong", c: [{ t: "text", v: "bold" }] },
        { t: "text", v: " text\nnext line" },
      ],
    });
    const ul = b[2];
    expect(ul?.t === "list" && ul.items.length).toBe(2);
    expect(ul?.t === "list" && ul.items[1]?.map((x) => x.t)).toEqual(["p", "list"]);
    const ol = b[3];
    expect(ol?.t === "list" && ol.ordered && ol.start).toBe(1);
    expect(b[6]).toEqual({ t: "code", lang: "go", v: "fmt.Println()" });
  });

  it("keeps an open fence as code to the end", () => {
    expect(parseMarkdown("```\nstill code\nmore")).toEqual([
      { t: "code", lang: "", v: "still code\nmore" },
    ]);
  });

  it("parses tables with alignment", () => {
    const b = parseMarkdown("| a | b |\n|:--|--:|\n| 1 | `x|y` |\n| 2 | 3 |");
    expect(b).toHaveLength(1);
    const t = b[0];
    if (t?.t !== "table") {
      throw new Error("no table");
    }
    expect(t.align).toEqual(["left", "right"]);
    expect(t.rows).toHaveLength(2);
    expect(t.rows[0]?.[1]).toEqual([{ t: "code", v: "x|y" }]);
  });

  it("keeps raw HTML as text", () => {
    const b = parseMarkdown('<script>alert(1)</script> <img src=x onerror="y">');
    expect(b).toEqual([
      { t: "p", c: [{ t: "text", v: '<script>alert(1)</script> <img src=x onerror="y">' }] },
    ]);
  });
});

describe("inlines", () => {
  it("parses emphasis, code, strike and escapes", () => {
    expect(inlines("*a* _b_ ~~c~~ `d` \\*e\\* snake_case_name")).toEqual([
      { t: "em", c: [{ t: "text", v: "a" }] },
      { t: "text", v: " " },
      { t: "em", c: [{ t: "text", v: "b" }] },
      { t: "text", v: " " },
      { t: "del", c: [{ t: "text", v: "c" }] },
      { t: "text", v: " " },
      { t: "code", v: "d" },
      { t: "text", v: " *e* snake_case_name" },
    ]);
  });

  it("links only https URLs", () => {
    expect(inlines("[ok](https://example.com/a)")).toEqual([
      { t: "link", href: "https://example.com/a", c: [{ t: "text", v: "ok" }] },
    ]);
    expect(inlines("[bad](javascript:alert(1))")).toEqual([{ t: "text", v: "bad" }]);
    expect(inlines("[plain](http://example.com)")).toEqual([{ t: "text", v: "plain" }]);
    expect(inlines("see https://example.com/x.")).toEqual([
      { t: "text", v: "see " },
      { t: "link", href: "https://example.com/x", c: [{ t: "text", v: "https://example.com/x" }] },
      { t: "text", v: "." },
    ]);
  });

  it("shows an image as its alt text and loads nothing", () => {
    expect(inlines("![logo](https://example.com/a.png)")).toEqual([
      { t: "text", v: "[image: logo]" },
    ]);
  });

  it("finds files of the workspace", () => {
    expect(inlines("`src/a.ts:12`", "/work")).toEqual([
      { t: "code", v: "src/a.ts:12", file: { path: "src/a.ts", line: 12 } },
    ]);
    expect(inlines("in /work/web/x.svelte:3:4 now", "/work")).toEqual([
      { t: "text", v: "in " },
      {
        t: "file",
        ref: { path: "web/x.svelte", line: 3, col: 4 },
        c: [{ t: "text", v: "/work/web/x.svelte:3:4" }],
      },
      { t: "text", v: " now" },
    ]);
    expect(inlines("[the parser](web/src/lib/markdown.ts#L40)")).toEqual([
      {
        t: "file",
        ref: { path: "web/src/lib/markdown.ts", line: 40 },
        c: [{ t: "text", v: "the parser" }],
      },
    ]);
    // An https URL with a path is a link, not a file.
    expect(inlines("https://example.com/a/b.ts")[0]?.t).toBe("link");
  });
});

describe("fileRef", () => {
  it("accepts workspace paths and refuses others", () => {
    expect(fileRef("main.go", "")).toEqual({ path: "main.go" });
    expect(fileRef("./cmd/jad/main.go:7", "")).toEqual({ path: "cmd/jad/main.go", line: 7 });
    expect(fileRef("Makefile", "")).toEqual({ path: "Makefile" });
    expect(fileRef("console.log", "")).toBeNull();
    expect(fileRef("v1.2", "")).toBeNull();
    expect(fileRef("../etc/passwd.txt", "")).toBeNull();
    expect(fileRef("a/../../b.ts", "")).toBeNull();
    expect(fileRef("/etc/hosts.conf", "/work")).toBeNull();
    expect(fileRef("/work/a/b.ts", "/work")).toEqual({ path: "a/b.ts" });
    expect(fileRef("internal/guest", "")).toBeNull();
  });
});

describe("safeHref", () => {
  it("allows https only", () => {
    expect(safeHref("https://a.example/")).toBe("https://a.example/");
    expect(safeHref("data:text/html,x")).toBe("");
    expect(safeHref("JAVASCRIPT:alert(1)")).toBe("");
    expect(safeHref("/relative")).toBe("");
  });
});

describe("highlight", () => {
  it("marks keywords, strings, numbers and comments", () => {
    expect(highlight('const x = "a"; // n\nreturn 42', "ts")).toEqual([
      { c: "kw", v: "const" },
      { c: "", v: " x = " },
      { c: "str", v: '"a"' },
      { c: "", v: "; " },
      { c: "com", v: "// n" },
      { c: "", v: "\n" },
      { c: "kw", v: "return" },
      { c: "", v: " " },
      { c: "num", v: "42" },
    ]);
  });
  it("colors diff lines and keeps the text", () => {
    const t = highlight("@@ x\n-a\n+b\n c", "diff");
    expect(t.map((x) => x.c)).toEqual(["meta", "del", "add", ""]);
    expect(t.map((x) => x.v).join("")).toBe("@@ x\n-a\n+b\n c");
  });
  it("keeps every character", () => {
    const code = "x = 'it\\'s' # c\nprint(0x1F)";
    expect(
      highlight(code, "py")
        .map((x) => x.v)
        .join(""),
    ).toBe(code);
  });
});

describe("sessionLines", () => {
  it("copies the commands without the prompts and the output", () => {
    const code =
      "$ g=$(ls | head -1)\n$ podman run --rm \\\n    --mount x \\\n    img version\njad-guest v0.3.0\n# dnf install podman\n";
    const s = sessionLines(code, "console");
    expect(s?.map((x) => x.prompt)).toEqual(["$ ", "$ ", "", "", "", "# "]);
    expect(s?.[4]?.output).toBe(true);
    expect(sessionCommands(s ?? [])).toBe(
      "g=$(ls | head -1)\npodman run --rm \\\n    --mount x \\\n    img version\ndnf install podman",
    );
  });
  it("knows the prompt of user@host", () => {
    const s = sessionLines("nis@rhel:~$ getenforce\nEnforcing", "console");
    expect(s?.[0]).toEqual({ prompt: "nis@rhel:~$ ", text: "getenforce", output: false });
    expect(s?.[1]?.output).toBe(true);
  });
  it("leaves a console block with no prompt and a script alone", () => {
    expect(sessionLines("ls -l\nmake", "console")).toBeNull();
    expect(sessionLines("# a comment\nls", "bash")).toBeNull();
    expect(sessionLines("echo $ x", "ts")).toBeNull();
  });
  it("takes a shell block that starts with a prompt, but not # as a prompt", () => {
    const s = sessionLines("$ ls\n# a comment", "sh");
    expect(sessionCommands(s ?? [])).toBe("ls");
  });
});
