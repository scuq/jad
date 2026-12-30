import { describe, expect, it } from "vitest";
import { changedSince, dirsToRefresh, join, parentDir, reverseSort, sortEntries } from "./editor";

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

describe("sortEntries", () => {
  const list = [
    { name: "PHASE-128.md", mtime: 300 },
    { name: "PHASE-30.md", mtime: 100 },
    { name: "src", dir: true, mtime: 500 },
    { name: "PHASE-31.md", mtime: 200 },
    { name: "docs", dir: true, mtime: 50 },
    { name: "a.md", mtime: 200 },
  ];
  const names = (l: { name: string }[]) => l.map((e) => e.name);
  it("puts the oldest first", () => {
    expect(names(sortEntries(list, "oldest"))).toEqual([
      "docs",
      "src",
      "PHASE-30.md",
      "a.md",
      "PHASE-31.md",
      "PHASE-128.md",
    ]);
  });
  it("puts the newest first", () => {
    expect(names(sortEntries(list, "newest"))).toEqual([
      "src",
      "docs",
      "PHASE-128.md",
      "a.md",
      "PHASE-31.md",
      "PHASE-30.md",
    ]);
  });
  it("sorts numbers in names as numbers", () => {
    expect(names(sortEntries(list, "name"))).toEqual([
      "docs",
      "src",
      "a.md",
      "PHASE-30.md",
      "PHASE-31.md",
      "PHASE-128.md",
    ]);
  });
  it("sorts by name from Z to A", () => {
    expect(names(sortEntries(list, "name-desc"))).toEqual([
      "src",
      "docs",
      "PHASE-128.md",
      "PHASE-31.md",
      "PHASE-30.md",
      "a.md",
    ]);
  });
  it("turns each sort order around", () => {
    expect(reverseSort("name")).toBe("name-desc");
    expect(reverseSort("name-desc")).toBe("name");
    expect(reverseSort("oldest")).toBe("newest");
    expect(reverseSort("newest")).toBe("oldest");
  });
  it("sorts by name without mtime", () => {
    expect(names(sortEntries([{ name: "b" }, { name: "a" }], "oldest"))).toEqual(["a", "b"]);
  });
});
