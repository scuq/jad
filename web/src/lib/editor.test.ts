import { describe, expect, it } from "vitest";
import { changedSince, dirsToRefresh, join, parentDir } from "./editor";

describe("editor helpers", () => {
  it("join and split paths", () => {
    expect(join(".", "a.go")).toBe("a.go");
    expect(join("src", "a.go")).toBe("src/a.go");
    expect(parentDir("a.go")).toBe(".");
    expect(parentDir("src/sub/a.go")).toBe("src/sub");
  });

  it("find the changes after a generation", () => {
    const fc = { gen: 5, reset: 2, paths: { "a.go": 4, "src/b.go": 5 } };
    expect(changedSince("a.go", 3, fc)).toBe(true);
    expect(changedSince("a.go", 4, fc)).toBe(false);
    expect(changedSince("c.go", 4, fc)).toBe(false);
    expect(changedSince("c.go", 1, fc)).toBe(true);
    expect(dirsToRefresh([".", "src", "doc"], 4, fc)).toEqual(["src"]);
    expect(dirsToRefresh([".", "src", "doc"], 3, fc)).toEqual([".", "src"]);
    expect(dirsToRefresh([".", "src"], 1, fc)).toEqual([".", "src"]);
  });
});
