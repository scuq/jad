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
