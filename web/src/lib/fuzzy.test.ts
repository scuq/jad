import { describe, expect, it } from "vitest";
import { marks, positions, rank, score } from "./fuzzy";

describe("fuzzy match", () => {
  it("needs the characters in order", () => {
    expect(score("abc", "a/b/c.go")).not.toBeNull();
    expect(score("cba", "a/b/c.go")).toBeNull();
    expect(score("", "x")).toBe(0);
    expect(score("A B", "a/b")).not.toBeNull();
  });

  it("ranks the base name and runs of characters first", () => {
    const files = [
      "internal/daemon/api.go",
      "web/src/App.svelte",
      "internal/auth/auth.go",
      "README.md",
    ];
    expect(rank("auth", files, (f) => f, 10)[0]).toBe("internal/auth/auth.go");
    expect(rank("api", files, (f) => f, 10)[0]).toBe("internal/daemon/api.go");
    expect(rank("app", files, (f) => f, 10)[0]).toBe("web/src/App.svelte");
    expect(rank("zzz", files, (f) => f, 10)).toEqual([]);
    expect(rank("", files, (f) => f, 2)).toHaveLength(2);
  });
});

describe("positions and marks", () => {
  it("gives the matched characters in order", () => {
    expect(positions("edr", "editor")).toEqual([0, 1, 5]);
    expect(positions("zz", "editor")).toEqual([]);
  });
  it("splits a text at the matches", () => {
    expect(marks("editor", [0, 1, 5])).toEqual([
      { text: "ed", hit: true },
      { text: "ito", hit: false },
      { text: "r", hit: true },
    ]);
  });
  it("adds the bonus to the rank", () => {
    const items = [
      { p: "repos/jad", g: false },
      { p: "repos/jadx", g: true },
    ];
    expect(
      rank(
        "jad",
        items,
        (i) => i.p,
        2,
        (i) => (i.g ? 1 : 0),
      )[0]?.p,
    ).toBe("repos/jadx");
  });
});
