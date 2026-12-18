import { describe, expect, it } from "vitest";
import { changedDirs, codeClass, codes } from "./git";

describe("git helpers", () => {
  const files = [
    { path: "a.txt", code: "M" },
    { path: "src/deep/b.go", code: "?" },
    { path: "src/c.go", code: "D" },
  ];

  it("map paths to codes and find changed directories", () => {
    expect(codes(files)["src/c.go"]).toBe("D");
    expect([...changedDirs(files)].sort()).toEqual(["src", "src/deep"]);
  });

  it("class codes", () => {
    expect(codeClass("M")).toBe("changed");
    expect(codeClass("R")).toBe("changed");
    expect(codeClass("?")).toBe("new");
    expect(codeClass("D")).toBe("gone");
    expect(codeClass("U")).toBe("conflict");
  });
});

import { encodePath, previewKind } from "./preview";

describe("preview helpers", () => {
  it("know the kinds", () => {
    expect(previewKind("docs/README.md")).toBe("markdown");
    expect(previewKind("a/B.PNG")).toBe("image");
    expect(previewKind("x.md/main.go")).toBeNull();
    expect(previewKind("Makefile")).toBeNull();
  });
  it("encode the parts of a path", () => {
    expect(encodePath("a b/c#d.md")).toBe("a%20b/c%23d.md");
  });
});
