import { describe, expect, it } from "vitest";
import { fileURI, hoverText, pathOf, serverOf } from "./lsp";

describe("lsp helpers", () => {
  it("map paths and URIs of the work directory", () => {
    expect(fileURI("src/a b.go")).toBe("file:///work/src/a%20b.go");
    expect(pathOf("file:///work/src/a%20b.go")).toBe("src/a b.go");
    expect(pathOf("file:///usr/local/go/src/fmt/print.go")).toBeNull();
    expect(pathOf("file:///work/../etc/passwd")).toBeNull();
    expect(pathOf("file:///workx/a")).toBeNull();
  });
  it("turn hover contents into Markdown", () => {
    expect(hoverText({ kind: "markdown", value: "**x**" })).toEqual(["**x**"]);
    expect(hoverText([{ language: "go", value: "func f()" }, "", "doc"])).toEqual([
      "```go\nfunc f()\n```",
      "doc",
    ]);
  });
  it("share one server for TypeScript and JavaScript", () => {
    expect(serverOf.javascript).toBe(serverOf.typescript);
    expect(serverOf.markdown).toBeUndefined();
  });
});
